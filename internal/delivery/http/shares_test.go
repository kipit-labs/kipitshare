package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
)

func listShares(t *testing.T, a *API, cookie, state string) []shareView {
	t.Helper()
	w := do(a, "GET", "/api/v1/shares?state="+state, "", cookie, "")
	var list []shareView
	if err := json.Unmarshal(w.Body.Bytes(), &list); w.Code != http.StatusOK || err != nil {
		t.Fatalf("list %s: %d %s", state, w.Code, w.Body)
	}
	return list
}

func byID(list []shareView, id string) shareView {
	for _, s := range list {
		if s.ID == id {
			return s
		}
	}
	return shareView{}
}

// The shares API: create with its defaults and its checks, list by state, revoke; deleting the file ends its shares.
func TestSharesAPI(t *testing.T) {
	a := newAPI(t)
	ana := member(t, a, "ana@b.c", "Ana")
	up := putFile(t, a, "trip.mp4", "0123456789")

	for body, field := range map[string]string{
		`{"fileId":"` + up.ID + `"}`: "expiresAt",
		`{"fileId":"` + up.ID + `","expiresIn":3600,"expiresAt":"2030-01-01T00:00:00Z"}`: "expiresAt",
		`{"fileId":"` + up.ID + `","expiresIn":31708800}`:                                "expiresIn",
		`{"fileId":"` + up.ID + `","expiresIn":3600,"maxDownloads":0}`:                   "maxDownloads",
		`{"fileId":"nope","expiresIn":3600}`:                                             "fileId",
	} {
		w := do(a, "POST", "/api/v1/shares", body, ana, "")
		var e apiError
		_ = json.Unmarshal(w.Body.Bytes(), &e)
		if w.Code != http.StatusBadRequest || e.Code != "invalid_share" || e.Params["field"] != field {
			t.Errorf("%s: %d %s, want invalid %s", body, w.Code, w.Body, field)
		}
	}
	if w := do(a, "POST", "/api/v1/shares", `{"fileId":`, ana, ""); w.Code != http.StatusBadRequest {
		t.Errorf("bad JSON: %d", w.Code)
	}

	w := do(a, "POST", "/api/v1/shares", `{"fileId":"`+up.ID+`","expiresIn":86400,"password":"maple river","maxDownloads":3}`, ana, "")
	var v shareView
	if err := json.Unmarshal(w.Body.Bytes(), &v); w.Code != http.StatusCreated || err != nil {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	now := env(a).clock.Now()
	if v.URL != "https://get.example.com/d/"+v.ID || v.Name != "trip.mp4" || v.State != "active" || !v.Password ||
		*v.MaxDownloads != 3 || !v.DeleteFileOnEnd || !v.ExpiresAt.Equal(now.Add(24*time.Hour)) || v.File.ID != up.ID ||
		strings.Contains(w.Body.String(), "maple river") {
		t.Errorf("created: %s", w.Body)
	}
	at := now.Add(48 * time.Hour).Format(time.RFC3339)
	w = do(a, "POST", "/api/v1/shares", `{"fileId":"`+up.ID+`","expiresAt":"`+at+`","deleteFileOnEnd":false,"displayName":"Ours"}`, ana, "")
	var kept shareView
	_ = json.Unmarshal(w.Body.Bytes(), &kept)
	if w.Code != http.StatusCreated || kept.DeleteFileOnEnd || kept.Name != "Ours" || kept.MaxDownloads != nil || kept.Password {
		t.Errorf("second: %d %s", w.Code, w.Body)
	}
	if f := listFiles(t, a, ana)[0]; f.Shares != 2 {
		t.Errorf("the file's shares: %d", f.Shares)
	}

	if w := do(a, "DELETE", "/api/v1/shares/"+v.ID, "", ana, ""); w.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", w.Code, w.Body)
	}
	if w := do(a, "DELETE", "/api/v1/shares/"+v.ID, "", ana, ""); w.Code != http.StatusNoContent {
		t.Errorf("revoke again: %d", w.Code)
	}
	if w := do(a, "DELETE", "/api/v1/shares/nope", "", ana, ""); w.Code != http.StatusNotFound || code(t, w) != "not_found" {
		t.Errorf("revoke unknown: %d %s", w.Code, w.Body)
	}
	if l := listShares(t, a, ana, "active"); len(l) != 1 || l[0].ID != kept.ID {
		t.Errorf("active: %+v", l)
	}
	if l := listShares(t, a, ana, "ended"); len(l) != 1 || l[0].EndReason != "revoked" || l[0].EndedAt == nil {
		t.Errorf("ended: %+v", l)
	}
	if l := listShares(t, a, ana, ""); len(l) != 2 {
		t.Errorf("all: %+v", l)
	}
	if w := do(a, "GET", "/api/v1/shares?state=locked", "", ana, ""); w.Code != http.StatusBadRequest {
		t.Errorf("unknown state: %d", w.Code)
	}

	other := putFile(t, a, "other.txt", "x")
	gone := newShare(t, a, other.ID, func(*shares.New) {})
	if w := do(a, "DELETE", "/api/v1/files/"+other.ID, "", ana, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete file: %d", w.Code)
	}
	if s := byID(listShares(t, a, ana, "ended"), gone.ID); s.EndReason != "file_deleted" {
		t.Errorf("a deleted file's share: %+v", s)
	}

	// Past its end, a share reads ended before the sweeper writes it.
	env(a).clock.add(49 * time.Hour)
	l := listShares(t, a, ana, "ended")
	if s := byID(l, kept.ID); len(l) != 3 || s.EndReason != "expired" || !s.EndedAt.Equal(s.ExpiresAt) {
		t.Errorf("expired: %+v", l)
	}
}

// A share's password comes back to its creator and the admins while the share is on, each view in the activity log.
func TestSharePassword(t *testing.T) {
	a := newAPI(t)
	admin := session(t, do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","name":"Admin","password":"correct horse battery"}`, "", ""))
	ana := member(t, a, "ana@b.c", "Ana")
	bob := member(t, a, "bob@b.c", "Bob")
	up := putFile(t, a, "trip.mp4", "0123456789")

	create := func(body string) shareView {
		t.Helper()
		w := do(a, "POST", "/api/v1/shares", `{"fileId":"`+up.ID+`","expiresIn":86400`+body+`}`, ana, "")
		var v shareView
		if err := json.Unmarshal(w.Body.Bytes(), &v); w.Code != http.StatusCreated || err != nil {
			t.Fatalf("create: %d %s", w.Code, w.Body)
		}
		return v
	}
	locked, open := create(`,"password":"oboe-fish"`), create("")
	if locked.CreatedBy == "" || byID(listShares(t, a, bob, "all"), locked.ID).CreatedBy != locked.CreatedBy {
		t.Errorf("createdBy: %+v", locked)
	}

	for who, cookie := range map[string]string{"creator": ana, "admin": admin} {
		w := do(a, "GET", "/api/v1/shares/"+locked.ID+"/password", "", cookie, "")
		if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"password":"oboe-fish"}` || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s %q", who, w.Code, w.Body, w.Header().Get("Cache-Control"))
		}
	}
	if w := do(a, "GET", "/api/v1/shares/"+locked.ID+"/password", "", bob, ""); w.Code != http.StatusForbidden || code(t, w) != "not_your_share" {
		t.Errorf("another member: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/v1/shares/"+open.ID+"/password", "", ana, ""); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"password":""}` {
		t.Errorf("no password: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/v1/shares/nope/password", "", ana, ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown: %d %s", w.Code, w.Body)
	}

	w := do(a, "GET", "/api/v1/history", "", admin, "")
	var events []struct{ Kind, ShareID, Detail string }
	_ = json.Unmarshal(w.Body.Bytes(), &events)
	viewed := map[string]bool{}
	for _, e := range events {
		if e.Kind == "password_viewed" && e.ShareID == locked.ID {
			viewed[e.Detail] = true
		}
	}
	if len(viewed) != 2 || !viewed["Ana"] || !viewed["Admin"] {
		t.Errorf("views logged: %s", w.Body)
	}

	// An ended share forgets its password.
	if w := do(a, "DELETE", "/api/v1/shares/"+locked.ID, "", ana, ""); w.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", w.Code)
	}
	if w := do(a, "GET", "/api/v1/shares/"+locked.ID+"/password", "", ana, ""); w.Code != http.StatusConflict || code(t, w) != "password_not_kept" {
		t.Errorf("ended: %d %s", w.Code, w.Body)
	}
	if sh := getShare(t, a, locked.ID); sh.Password != "" || sh.PasswordHash == "" {
		t.Errorf("ended share keeps %q, hash %q", sh.Password, sh.PasswordHash)
	}
}
