package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

type bearer struct {
	secret string
	next   http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.secret)
	return b.next.RoundTrip(r)
}

// bot is a script with an API token: no cookies, the token on every request.
func (a *testApp) bot(t *testing.T, secret string) *client {
	return &client{t: t, base: a.url, http: &http.Client{Transport: bearer{secret, http.DefaultTransport}}}
}

type token struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Secret string `json:"secret"`
}

// newToken makes an API token as c.
func newToken(t *testing.T, c *client, name string) token {
	t.Helper()
	var tok token
	want(t, "new token", c.do("POST", "/api/v1/tokens", map[string]string{"name": name}, &tok), http.StatusCreated)
	if !strings.HasPrefix(tok.Secret, "ks_") {
		t.Fatalf("token %+v", tok)
	}
	return tok
}

type status struct {
	ActiveShares int   `json:"activeShares"`
	Shares       int   `json:"shares"`
	Files        int   `json:"files"`
	Bytes        int64 `json:"bytes"`
	LockedShares int   `json:"lockedShares"`
}

type event struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	ShareName string `json:"shareName"`
	FilePath  string `json:"filePath"`
	IP        string `json:"ip"`
}

// The converter's flow: an admin makes a token; a script uploads a film with it and shares it; the recipient
// downloads it from the public listener. /api/v1/status tells the control panel when the app may be scaled down,
// a quarter of an hour after the last download. The token reaches files, uploads, shares and the status only, until
// it is revoked.
func TestJourneyConverter(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	tok := newToken(t, adm, "converter")
	var listed []token
	r := adm.do("GET", "/api/v1/tokens", nil, &listed)
	if r.status != http.StatusOK || len(listed) != 1 || listed[0].Name != "converter" || strings.Contains(r.String(), tok.Secret) {
		t.Fatalf("tokens: %d %s", r.status, r)
	}

	bot := app.bot(t, tok.Secret)
	var st status
	want(t, "status, empty", bot.do("GET", "/api/v1/status", nil, &st), http.StatusOK)
	if st != (status{}) {
		t.Errorf("empty status: %+v", st)
	}
	var running struct{ Version string }
	if bot.do("GET", "/api/v1/status", nil, &running); running.Version != "1.2.3" {
		t.Errorf("the running version: %q", running.Version)
	}
	var f struct{ ID string }
	want(t, "upload", bot.raw("POST", "/api/v1/files?name=film.mp4", strings.NewReader("0123456789"), nil), http.StatusCreated)
	for _, file := range bot.library() {
		f.ID = file.ID
	}
	var sh share
	want(t, "share", bot.do("POST", "/api/v1/shares", map[string]any{"fileId": f.ID, "password": "pw", "maxDownloads": 1,
		"expiresIn": 86400}, &sh), http.StatusCreated)
	want(t, "status, shared", bot.do("GET", "/api/v1/status", nil, &st), http.StatusOK)
	if st != (status{ActiveShares: 1, Shares: 1, Files: 1, Bytes: 10}) {
		t.Errorf("shared: %+v", st)
	}

	ana := app.recipient(t)
	d := "/d/" + sh.ID
	want(t, "unlock", ana.raw("POST", d+"/unlock", strings.NewReader(`{"password":"pw"}`), nil), http.StatusNoContent)
	if r := ana.raw("GET", d+"/file", nil, nil); r.status != http.StatusOK || string(r.body) != "0123456789" {
		t.Fatalf("download: %d %q", r.status, r.body)
	}
	// The share's recap and the library count the download.
	var recaps []struct {
		Files []struct{ Downloads int }
		Recap struct {
			Visits     int
			BytesSent  int64
			LastSentAt *time.Time
		}
	}
	want(t, "recap", adm.do("GET", "/api/v1/shares", nil, &recaps), http.StatusOK)
	if got := recaps[0]; len(recaps) != 1 || got.Recap.Visits != 1 || got.Recap.BytesSent != 10 || got.Recap.LastSentAt == nil ||
		len(got.Files) != 1 || got.Files[0].Downloads != 1 {
		t.Errorf("recap: %+v", recaps)
	}
	if f := bot.library()["film.mp4"]; f.Downloads != 1 {
		t.Errorf("the library's count: %+v", f)
	}
	// Ended at its limit, but downloaded a moment ago: a resume may follow, the app stays up. The header's count, the
	// shares active now, is down already.
	app.clock.add(14 * time.Minute)
	want(t, "status, just downloaded", bot.do("GET", "/api/v1/status", nil, &st), http.StatusOK)
	if st.ActiveShares != 1 || st.Shares != 0 {
		t.Errorf("just downloaded: %+v", st)
	}
	app.clock.add(2 * time.Minute)
	want(t, "status, quiet", bot.do("GET", "/api/v1/status", nil, &st), http.StatusOK)
	if st.ActiveShares != 0 {
		t.Errorf("a quarter of an hour later: %+v", st)
	}

	var events []event
	want(t, "activity", adm.do("GET", "/api/v1/history", nil, &events), http.StatusOK)
	if len(events) < 3 || events[0].Kind != "ended" || events[1].Kind != "download" || events[1].ShareName != "film.mp4" ||
		events[1].IP == "" || events[len(events)-1].Kind != "upload" || events[len(events)-1].FilePath != "film.mp4" {
		t.Fatalf("activity: %+v", events)
	}
	var older []event
	want(t, "activity, older", adm.do("GET", "/api/v1/history?before="+events[0].ID, nil, &older), http.StatusOK)
	if len(older) != len(events)-1 || older[0].ID != events[1].ID {
		t.Errorf("older: %+v", older)
	}

	for _, p := range []string{"/api/v1/history", "/api/v1/tokens", "/api/auth/state", "/api/admin/invites"} {
		want(t, "token on "+p, bot.do("GET", p, nil, nil), http.StatusForbidden, "token_forbidden")
	}
	want(t, "no such token", app.bot(t, "ks_nope").do("GET", "/api/v1/files", nil, nil), http.StatusUnauthorized, "invalid_token")
	want(t, "revoke", adm.do("DELETE", "/api/v1/tokens/"+tok.ID, nil, nil), http.StatusNoContent)
	want(t, "revoked", bot.do("GET", "/api/v1/files", nil, nil), http.StatusUnauthorized, "invalid_token")
	want(t, "revoked twice", adm.do("DELETE", "/api/v1/tokens/"+tok.ID, nil, nil), http.StatusNotFound)
	want(t, "no name", adm.do("POST", "/api/v1/tokens", map[string]string{"name": " "}, nil), http.StatusBadRequest, "invalid_token_name")
}
