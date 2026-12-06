package main

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

type share struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	State     string `json:"state"`
	EndReason string `json:"endReason"`
	Downloads int    `json:"downloads"`
}

// recipient is curl with a cookie jar on the public listener: the README's recipe.
func (a *testApp) recipient(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: a.publicURL, http: &http.Client{Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *client) shares(state string) map[string]share {
	c.t.Helper()
	var list []share
	want(c.t, "shares", c.do("GET", "/api/v1/shares?state="+state, nil, &list), http.StatusOK)
	m := map[string]share{}
	for _, s := range list {
		m[s.ID] = s
	}
	return m
}

// An admin shares an upload with a password and one download; a recipient fetches it with curl, broken off and
// resumed, and counts once; the next recipient finds the share ended. The sweeper ends a share past its end and
// deletes its file once nobody downloads it anymore, and keeps a dropped file.
func TestJourneyShares(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	var film, drop domain.File
	want(t, "upload", adm.raw("POST", "/api/v1/files?name=film.mkv", strings.NewReader("0123456789"), nil), http.StatusCreated)
	lib := filepath.Join(app.dir, "library")
	if err := os.WriteFile(filepath.Join(lib, "dropped.iso"), []byte("iso"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := app.scan(t.Context()); err != nil {
			t.Fatal(err)
		}
		app.clock.add(10 * time.Second)
	}
	files := adm.library()
	film, drop = files["film.mkv"], files["dropped.iso"]

	var one share
	want(t, "share", adm.do("POST", "/api/v1/shares", map[string]any{"fileId": film.ID, "password": "correct horse",
		"maxDownloads": 1, "expiresIn": 3600}, &one), http.StatusCreated)
	var kept share
	want(t, "share the drop", adm.do("POST", "/api/v1/shares", map[string]any{"fileId": drop.ID, "expiresIn": 3600}, &kept),
		http.StatusCreated)
	d := "/d/" + one.ID
	var pw struct{ Password string }
	want(t, "password back", adm.do("GET", "/api/v1/shares/"+one.ID+"/password", nil, &pw), http.StatusOK)
	if pw.Password != "correct horse" {
		t.Errorf("password back: %q", pw.Password)
	}
	if !strings.HasSuffix(one.URL, d) {
		t.Errorf("url %q", one.URL)
	}

	// curl -c jar --json '{"password":"…"}' …/unlock, then curl -b jar -OJ -C - …/file
	ana := app.recipient(t)
	want(t, "file first", ana.raw("GET", d+"/file", nil, nil), http.StatusSeeOther)
	want(t, "wrong password", ana.raw("POST", d+"/unlock", strings.NewReader(`{"password":"wrong"}`), nil), http.StatusUnauthorized,
		"wrong_password")
	want(t, "unlock", ana.raw("POST", d+"/unlock", strings.NewReader(`{"password":"correct horse"}`),
		map[string]string{"Content-Type": "application/json"}), http.StatusNoContent)
	r := ana.raw("GET", d+"/file", nil, map[string]string{"Range": "bytes=0-3"})
	want(t, "cut short", r, http.StatusPartialContent)
	if adm.shares("all")[one.ID].Downloads != 0 {
		t.Fatal("a part counted")
	}
	r = ana.raw("GET", d+"/file", nil, map[string]string{"Range": "bytes=4-", "If-Range": r.header.Get("ETag")})
	if r.status != http.StatusPartialContent || string(r.body) != "456789" {
		t.Fatalf("resumed: %d %q", r.status, r.body)
	}
	if s := adm.shares("ended")[one.ID]; s.Downloads != 1 || s.EndReason != "limit" {
		t.Fatalf("after the download: %+v", s)
	}
	want(t, "password of an ended share", adm.do("GET", "/api/v1/shares/"+one.ID+"/password", nil, nil), http.StatusConflict,
		"password_not_kept")
	want(t, "next recipient", app.recipient(t).raw("POST", d+"/unlock", strings.NewReader(`{"password":"correct horse"}`), nil),
		http.StatusNotFound, "not_found")
	want(t, "again, resumed", ana.raw("GET", d+"/file", nil, map[string]string{"Range": "bytes=8-"}), http.StatusPartialContent)

	// Past their end: ended; the film stays while ana's session lives, then goes; the drop stays.
	app.clock.add(time.Hour)
	sweep := func() {
		t.Helper()
		if err := app.sweep(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	sweep()
	if s := adm.shares("ended")[kept.ID]; s.EndReason != "expired" {
		t.Errorf("past its end: %+v", s)
	}
	if _, ok := adm.library()["film.mkv"]; !ok {
		t.Fatal("deleted under a live session")
	}
	app.clock.add(6 * time.Hour)
	sweep()
	files = adm.library()
	if _, ok := files["film.mkv"]; ok {
		t.Error("the film is still listed")
	}
	if _, err := os.Stat(filepath.Join(lib, "film.mkv")); !os.IsNotExist(err) {
		t.Errorf("the film is still on the disk: %v", err)
	}
	if _, ok := files["dropped.iso"]; !ok {
		t.Error("the drop went with its share")
	}

	events, err := app.st.ListEvents(t.Context(), "", 100)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range events {
		kinds = append(kinds, string(e.Kind)+":"+e.Detail)
	}
	got, _ := json.Marshal(kinds)
	for _, k := range []string{"upload:film.mkv", "drop:dropped.iso", "password_viewed:", "wrong_password:", "download:", "ended:limit", "ended:expired",
		"delete:film.mkv"} {
		if !strings.Contains(string(got), `"`+k) {
			t.Errorf("no %s event in %s", k, got)
		}
	}
}
