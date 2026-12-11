package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// The creator changes a share after making it: name, limit, end date, password, "delete file". Another member may
// not; an admin may. Each field is checked as at creation, and the activity log says who changed it.
func TestEditShare(t *testing.T) {
	a := newAPI(t)
	admin := session(t, do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","name":"Admin","password":"correct horse battery"}`, "", ""))
	ana := member(t, a, "ana@b.c", "Ana")
	bob := member(t, a, "bob@b.c", "Bob")
	up := putFile(t, a, "trip.mp4", "0123456789")
	w := do(a, "POST", "/api/v1/shares", `{"fileId":"`+up.ID+`","expiresIn":86400,"password":"pw","maxDownloads":1}`, ana, "")
	var v shareView
	if err := json.Unmarshal(w.Body.Bytes(), &v); w.Code != http.StatusCreated || err != nil {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	path := "/api/v1/shares/" + v.ID
	edit := func(cookie, body string) (shareView, *httptest.ResponseRecorder) {
		t.Helper()
		w := do(a, "PATCH", path, body, cookie, "")
		var got shareView
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		return got, w
	}

	for body, field := range map[string]string{
		`{"maxDownloads":0}`: "maxDownloads",
		`{"expiresIn":0}`:    "expiresIn",
		`{"expiresIn":3600,"expiresAt":"2030-01-01T00:00:00Z"}`: "expiresAt",
		`{"expiresAt":"2020-01-01T00:00:00Z"}`:                  "expiresAt",
		`{"displayName":"a\u0007b"}`:                            "displayName",
		`{"password":"` + strings.Repeat("x", 257) + `"}`:       "password",
	} {
		_, w := edit(ana, body)
		var e apiError
		_ = json.Unmarshal(w.Body.Bytes(), &e)
		if w.Code != http.StatusBadRequest || e.Code != "invalid_share" || e.Params["field"] != field {
			t.Errorf("%s: %d %s, want invalid %s", body, w.Code, w.Body, field)
		}
	}
	for _, body := range []string{`{"maxDownloads":`, `{"maxDownloads":"two"}`, `{"password":3}`} {
		if _, w := edit(ana, body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	if _, w := edit(bob, `{"displayName":"Mine"}`); w.Code != http.StatusForbidden || code(t, w) != "not_your_share" {
		t.Errorf("another member: %d %s", w.Code, w.Body)
	}
	if w := do(a, "PATCH", "/api/v1/shares/nope", `{}`, ana, ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown: %d", w.Code)
	}

	now := env(a).clock.Now()
	got, w := edit(ana, `{"displayName":" Our trip ","maxDownloads":null,"expiresIn":172800,"deleteFileOnEnd":false,"password":"new"}`)
	if w.Code != http.StatusOK || got.Name != "Our trip" || got.MaxDownloads != nil || !got.ExpiresAt.Equal(now.Add(48*time.Hour)) ||
		got.DeleteFileOnEnd || !got.Password || got.State != domain.StateActive {
		t.Fatalf("edited: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", path+"/password", "", ana, ""); !strings.Contains(w.Body.String(), `"new"`) {
		t.Errorf("the new password: %s", w.Body)
	}
	// A field left out keeps its value; the admin may change it too.
	if got, w := edit(admin, `{"maxDownloads":2}`); w.Code != http.StatusOK || *got.MaxDownloads != 2 || got.Name != "Our trip" || !got.Password {
		t.Errorf("by the admin: %d %s", w.Code, w.Body)
	}
	if got, _ := edit(ana, `{"password":""}`); got.Password {
		t.Error("the password stays")
	}

	w = do(a, "GET", "/api/v1/history", "", admin, "")
	var events []struct{ Kind, ShareID, Detail string }
	_ = json.Unmarshal(w.Body.Bytes(), &events)
	who := map[string]int{}
	for _, e := range events {
		if e.Kind == "edited" && e.ShareID == v.ID {
			who[e.Detail]++
		}
	}
	if who["Ana"] != 2 || who["Admin"] != 1 {
		t.Errorf("edits logged: %v", who)
	}
}

// A limit or an end date changed after the share ended opens it again; a limit at or under its downloads ends it;
// a new password unlocks a locked share. A revoked share stays revoked.
func TestEditReopens(t *testing.T) {
	a := newAPI(t)
	ana := member(t, a, "ana@b.c", "Ana")
	up := putFile(t, a, "trip.mp4", "0123456789")
	create := func(body string) string {
		t.Helper()
		w := do(a, "POST", "/api/v1/shares", `{"expiresIn":3600,"deleteFileOnEnd":false`+body+`}`, ana, "")
		var v shareView
		if err := json.Unmarshal(w.Body.Bytes(), &v); w.Code != http.StatusCreated || err != nil {
			t.Fatalf("create: %d %s", w.Code, w.Body)
		}
		return v.ID
	}
	edit := func(id, body string) shareView {
		t.Helper()
		w := do(a, "PATCH", "/api/v1/shares/"+id, body, ana, "")
		var got shareView
		if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != http.StatusOK || err != nil {
			t.Fatalf("edit %s: %d %s", body, w.Code, w.Body)
		}
		return got
	}

	// Ended at its limit: two more downloads open it again, and a new recipient gets in.
	full := create(`,"fileId":"` + up.ID + `","maxDownloads":1`)
	cid := newRecipient(a, "198.51.100.7")
	cid.unlock(full, "")
	cid.get("/d/"+full+"/file", "")
	if sh := getShare(t, a, full); sh.EndReason != domain.EndLimit {
		t.Fatalf("not at its limit: %+v", sh)
	}
	if got := edit(full, `{"maxDownloads":3}`); got.State != domain.StateActive || got.EndedAt != nil || got.EndReason != "" || got.Downloads != 1 {
		t.Errorf("reopened: %+v", got)
	}
	if w := newRecipient(a, "203.0.113.5").unlock(full, ""); w.Code != http.StatusNoContent {
		t.Errorf("a new recipient after reopening: %d", w.Code)
	}
	// Down to its downloads: it ends at once.
	if got := edit(full, `{"maxDownloads":1}`); got.State != domain.StateEnded || got.EndReason != domain.EndLimit {
		t.Errorf("limit lowered: %+v", got)
	}
	// Still under its end date only: raising the limit isn't enough once it expired; a new end date is.
	env(a).clock.add(2 * time.Hour)
	if got := edit(full, `{"maxDownloads":5}`); got.State != domain.StateEnded {
		t.Errorf("reopened past its end date: %+v", got)
	}
	if got := edit(full, `{"expiresIn":3600}`); got.State != domain.StateActive {
		t.Errorf("a new end date: %+v", got)
	}

	// Locked after wrong passwords: a new password unlocks it.
	locked := create(`,"fileId":"` + up.ID + `","password":"pw"`)
	for range domain.LockAfter {
		if _, err := env(a).st.FailPassword(t.Context(), locked, "", env(a).clock.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if got := edit(locked, `{"displayName":"x"}`); got.State != domain.StateLocked {
		t.Errorf("a new name unlocks: %+v", got)
	}
	if got := edit(locked, `{"password":"other"}`); got.State != domain.StateActive || got.FailedAttempts != 0 {
		t.Errorf("a new password: %+v", got)
	}

	// Ended at its limit, its file deleted since by the sweeper: it can't be served again.
	alone := putFile(t, a, "alone.mp4", "0123456789") // no other share keeps it
	swept := create(`,"fileId":"` + alone.ID + `","maxDownloads":1,"deleteFileOnEnd":true`)
	dan := newRecipient(a, "198.51.100.9")
	dan.unlock(swept, "")
	dan.get("/d/"+swept+"/file", "")
	env(a).clock.add(7 * time.Hour) // past the session's life
	if err := env(a).sh.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if w := do(a, "PATCH", "/api/v1/shares/"+swept, `{"maxDownloads":3}`, ana, ""); w.Code != http.StatusConflict || code(t, w) != "share_over" {
		t.Errorf("its file deleted: %d %s", w.Code, w.Body)
	}

	// Revoked: nothing changes it.
	gone := create(`,"fileId":"` + up.ID + `"`)
	do(a, "DELETE", "/api/v1/shares/"+gone, "", ana, "")
	if w := do(a, "PATCH", "/api/v1/shares/"+gone, `{"expiresIn":3600}`, ana, ""); w.Code != http.StatusConflict || code(t, w) != "share_over" {
		t.Errorf("revoked: %d %s", w.Code, w.Body)
	}
}

// A share of several files whose name is cleared gets its default name back: the first file's, as they share no folder.
func TestEditSeveralName(t *testing.T) {
	a := newAPI(t)
	ana := member(t, a, "ana@b.c", "Ana")
	x, y := putFile(t, a, "trip.jpg", "a"), putFile(t, a, "b.jpg", "b")
	w := do(a, "POST", "/api/v1/shares", `{"fileIds":["`+x.ID+`","`+y.ID+`"],"expiresIn":3600,"displayName":"Ours"}`, ana, "")
	var v shareView
	if err := json.Unmarshal(w.Body.Bytes(), &v); w.Code != http.StatusCreated || err != nil || v.Name != "Ours" {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	w = do(a, "PATCH", "/api/v1/shares/"+v.ID, `{"displayName":""}`, ana, "")
	if err := json.Unmarshal(w.Body.Bytes(), &v); w.Code != http.StatusOK || err != nil || v.Name != "trip" {
		t.Errorf("cleared: %d %s", w.Code, w.Body)
	}
}
