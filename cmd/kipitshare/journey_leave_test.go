package main

// Leaving kipitid: kipitshare keeps its people, the files, the share links and the API tokens, runs without kipitid, and
// knows everyone again when it connects to it later.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitshare/internal/config"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/sqlite"
)

// leaving is a world kipitshare was used in for a while: its own admin and Fay from before kipitid, Fay linked since;
// Ana, kipitid's admin, Bo and Oz, its other admin, who signed in from kipitid, Bo signed out everywhere since; Cy and
// Di, who never did; Eve, banned there. They hold files, an upload broken off, shares with and without a password and a
// limit, and API tokens.
type leaving struct {
	*world
	path      string
	ids       map[string]string // by subject
	film      share             // Ana's: a password, two downloads
	open      share             // Bo's: neither
	recipient *client           // halfway through the film
	upload    string            // Bo's, broken off after "hello"
	tokens    map[string]token  // by subject
}

func (l *leaving) asAdmin(subject string) *client {
	l.t.Helper()
	return l.signInFrom(&clienttest.User{Subject: subject, Groups: []string{"kipitshare:admin"}, AMR: []string{"pwd", "mfa"}})
}

// linkAt signs subject in at kipitid, where kipitshare asks for the password of their account, and links it. code
// passes the second factor of an account with one.
func (l *leaving) linkAt(subject, code string) *client {
	l.t.Helper()
	l.k.SignIn(&clienttest.User{Subject: subject, Email: subject + "@kipitshare.test", Name: subject})
	b := l.app.browser(l.t)
	if at := b.visit(kipitid.StartPath); at.String() != appURL+"/link-account" {
		l.t.Fatalf("%s landed on %s", subject, at)
	}
	linked := b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil)
	if code == "" {
		want(l.t, "link "+subject, linked, http.StatusOK)
		return b
	}
	want(l.t, "link "+subject, linked, http.StatusAccepted)
	want(l.t, "their second factor", b.do("POST", "/api/auth/mfa", map[string]string{"code": code}, nil), http.StatusOK)
	return b
}

// uploadAt is the header of a chunk of a resumable upload from offset.
func uploadAt(offset string) map[string]string {
	return map[string]string{"Tus-Resumable": "1.0.0", "Content-Type": "application/offset+octet-stream", "Upload-Offset": offset}
}

func newLeaving(t *testing.T) *leaving {
	t.Helper()
	alone := newTestApp(t)
	alone.join(t, alone.setUp(t), "sub-fay@kipitshare.test", "Fay")

	k := clienttest.NewKipitid(t, "kipitshare", oidcSecret)
	l := &leaving{path: filepath.Join(alone.dir, "kipitshare.db"), ids: map[string]string{}, tokens: map[string]token{}}
	l.world = connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	people := map[string]string{"sub-ana": "Ana", "sub-bo": "Bo", "sub-oz": "Oz", "sub-cy": "Cy", "sub-di": "Di", "sub-eve": "Eve", "sub-fay": "Fay"}
	for subject, name := range people {
		k.SetUser(kipitid.User{Subject: subject, Name: name, Picture: "v1"})
	}
	l.pull()
	ana, bo := l.asAdmin("sub-ana"), l.signInFrom(&clienttest.User{Subject: "sub-bo"})
	eve := l.signInFrom(&clienttest.User{Subject: "sub-eve"})
	l.asAdmin("sub-oz")
	l.linkAt("sub-fay", "")
	for subject, c := range map[string]*client{"sub-ana": ana, "sub-bo": bo, "sub-eve": eve} {
		l.tokens[subject] = newToken(t, c, subject)
	}
	l.fill(ana, bo, eve)
	k.SetUser(kipitid.User{Subject: "sub-eve", Name: "Eve", Picture: "v1", Banned: true})
	k.SignOutEverywhere("sub-bo")
	l.pull()
	for subject := range people {
		u, err := l.bySubject(subject)
		if err != nil {
			t.Fatal(err)
		}
		l.ids[subject] = u.ID
	}
	return l
}

// fill is what they do with kipitshare.
func (l *leaving) fill(ana, bo, eve *client) {
	t := l.t
	t.Helper()
	want(t, "ana's upload", ana.raw("POST", "/api/v1/files?name=film.mkv", strings.NewReader("0123456789"), nil), http.StatusCreated)
	want(t, "bo's, by token", l.app.bot(t, l.tokens["sub-bo"].Secret).raw("POST", "/api/v1/files?name=song.mp3", strings.NewReader("la la"), nil), http.StatusCreated)
	r := bo.raw("POST", "/api/v1/uploads", nil, map[string]string{"Tus-Resumable": "1.0.0", "Upload-Length": "11",
		"Upload-Metadata": "filename " + base64.StdEncoding.EncodeToString([]byte("holiday.mov"))})
	want(t, "bo's big upload", r, http.StatusCreated)
	l.upload = r.header.Get("Location")
	want(t, "its first chunk", bo.raw("PATCH", l.upload, strings.NewReader("hello"), uploadAt("0")), http.StatusNoContent)
	files := l.app.hashed(ana)
	for _, s := range []struct {
		by   *client
		body map[string]any
		to   *share
	}{
		{ana, map[string]any{"fileId": files["film.mkv"].ID, "password": "maple river", "maxDownloads": 2, "expiresIn": 86400}, &l.film},
		{bo, map[string]any{"fileId": files["song.mp3"].ID, "expiresIn": 86400}, &l.open},
		{eve, map[string]any{"fileIds": []string{files["film.mkv"].ID, files["song.mp3"].ID}, "password": "eve's", "expiresIn": 86400}, nil},
	} {
		var out share
		want(t, "share", s.by.do("POST", "/api/v1/shares", s.body, &out), http.StatusCreated)
		if s.to != nil {
			*s.to = out
		}
	}
	first := l.unlocked(l.app)
	want(t, "one of the film's downloads", first.raw("GET", "/d/"+l.film.ID+"/file", nil, nil), http.StatusOK)
	l.recipient = l.unlocked(l.app)
	want(t, "half of the other", l.recipient.raw("GET", "/d/"+l.film.ID+"/file", nil, map[string]string{"Range": "bytes=0-3"}), http.StatusPartialContent)
}

// unlocked is a new recipient past the film's password on app.
func (l *leaving) unlocked(app *testApp) *client {
	l.t.Helper()
	c := app.recipient(l.t)
	want(l.t, "a wrong password", c.raw("POST", "/d/"+l.film.ID+"/unlock", strings.NewReader(`{"password":"nope"}`), nil), http.StatusUnauthorized, "wrong_password")
	want(l.t, "unlock", c.raw("POST", "/d/"+l.film.ID+"/unlock", strings.NewReader(`{"password":"maple river"}`), nil), http.StatusNoContent)
	return c
}

// tokensHold checks who the API tokens let in on app: all but the one of Eve, banned.
func (l *leaving) tokensHold(when string, app *testApp) {
	l.t.Helper()
	for subject, tok := range l.tokens {
		r := app.bot(l.t, tok.Secret).do("GET", "/api/v1/files", nil, nil)
		if banned := subject == "sub-eve"; banned && r.code() != "invalid_token" || !banned && r.status != http.StatusOK {
			l.t.Errorf("%s, %s's token: %d %s", when, subject, r.status, r)
		}
	}
}

// leave is the command, run beside the app on its own connection, with kipitid's address in the settings.
func (l *leaving) leave(email, issuer string) (string, error) {
	l.t.Helper()
	st, err := sqlite.Open(l.t.Context(), l.path)
	if err != nil {
		l.t.Fatal(err)
	}
	defer st.Close()
	var out bytes.Buffer
	err = leaveKipitid(l.t.Context(), config.Config{AppURL: appURL, OIDCIssuer: issuer}, st, email, &out, slog.New(slog.DiscardHandler))
	return out.String(), err
}

// choose opens link (or what the command printed) and sets the password, with an email for someone who has none.
func choose(t *testing.T, app *testApp, link, email string) *client {
	t.Helper()
	_, fragment, _ := strings.Cut(link, "/reset-password#")
	fragment, _, _ = strings.Cut(fragment, "\n")
	q, err := url.ParseQuery(fragment)
	if err != nil || q.Get("token") == "" || (q.Get("email") != "") != (email != "") {
		t.Fatalf("the link in %q: %v", link, err)
	}
	c := app.client(t)
	want(t, "choose a password", c.do("POST", "/api/auth/password/reset", map[string]string{"token": q.Get("token"), "password": password, "email": email}, nil),
		http.StatusOK)
	return c
}

// A leave refused or interrupted changes nothing, in any table.
func TestJourneyLeaveKipitidAllOrNothing(t *testing.T) {
	l := newLeaving(t)
	before := rows(t, l.path)
	for what, c := range map[string][2]string{
		"no one's email":            {"nobody@kipitshare.test", l.k.URL},
		"not an email":              {"sub-ana", l.k.URL},
		"someone banned at kipitid": {"sub-eve@kipitshare.test", l.k.URL},
		"another kipitid's address": {"sub-ana@kipitshare.test", "https://id.example.com"},
		"no address":                {"sub-ana@kipitshare.test", ""},
	} {
		if out, err := l.leave(c[0], c[1]); err == nil || out != "" {
			t.Errorf("%s: left, %q", what, out)
		}
	}
	db, err := sql.Open("sqlite", l.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Its last write fails, all the others done.
	if _, err := db.ExecContext(t.Context(), `CREATE TRIGGER stop BEFORE UPDATE OF issuer ON identities BEGIN SELECT RAISE(ABORT, 'stopped'); END`); err != nil {
		t.Fatal(err)
	}
	if out, err := l.leave("sub-ana@kipitshare.test", l.k.URL); err == nil || !strings.Contains(err.Error(), "stopped") || out != "" {
		t.Errorf("interrupted: %q, %v", out, err)
	}
	if ts := differ(before, rows(t, l.path)); len(ts) != 0 {
		t.Errorf("a leave that failed changed %v", ts)
	}
	l.pull() // still connected
}

func TestJourneyLeaveKipitid(t *testing.T) {
	l := newLeaving(t)
	l.tokensHold("before leaving", l.app)
	before, onDisk := rows(t, l.path), volume(t, l.app.dir)
	out, err := l.leave("sub-ana@kipitshare.test", l.k.URL)
	if err != nil {
		t.Fatal(err)
	}
	after := rows(t, l.path)
	l.checkRows(before, after)

	// A server still running brings no one back, and signs no one in at kipitid.
	l.k.SetUser(kipitid.User{Subject: "sub-new", Name: "New"})
	if err := l.app.sync(context.Background()); err == nil || !strings.Contains(err.Error(), accounts.ErrLeftKipitid.Error()) {
		t.Errorf("synced after leaving: %v", err)
	}
	l.k.SignIn(&clienttest.User{Subject: "sub-bo", Email: "sub-bo@kipitshare.test"})
	b := l.app.browser(t)
	b.visit(kipitid.StartPath)
	want(t, "signed in at the kipitid left", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	if ts := differ(after, rows(t, l.path)); len(ts) > 1 || len(ts) == 1 && ts[0] != "audit_events" {
		t.Errorf("a server still running changed %v", ts)
	}

	app := l.app.restarted(t, func(*config.Config) {})
	if got := volume(t, app.dir); !maps.Equal(got, onDisk) {
		t.Errorf("on the volume: %v\nwas %v", got, onDisk)
	}
	l.sharesHold(app)
	l.tokensHold("after leaving", app)
	l.back(l.withoutKipitid(app, out))
}

// checkRows compares every table: the same, row for row, but for how people sign in.
func (l *leaving) checkRows(before, after map[string][]string) {
	t := l.t
	t.Helper()
	if ts := differ(before, after); !slices.Equal(ts, []string{"audit_events", "identities", "password_resets", "sessions", "settings", "user_groups", "users"}) {
		t.Errorf("leaving changed %v", ts)
	}
	for _, name := range []string{"files", "uploads", "shares", "share_files", "download_sessions", "download_progress", "events", "api_tokens"} {
		if len(after[name]) == 0 {
			t.Errorf("no %s to keep", name)
		}
	}
	if got := edited(after["identities"], " issuer=left:", " issuer="); !slices.Equal(got, before["identities"]) {
		t.Errorf("identities = %v\nwere %v", got, before["identities"])
	}
	const ban = `banned_at=\S.*? ban_reason=|kipitid_banned=\d|picture=\S*|avatar_id=\S*`
	if got, was := edited(after["users"], ban, ""), edited(before["users"], ban, ""); !slices.Equal(got, was) {
		t.Errorf("users = %v\nwere %v", got, was)
	}
	// kipitid's pictures can't be asked for anymore; its ids go too.
	if had, has := strings.Join(before["users"], "\n"), strings.Join(after["users"], "\n"); !strings.Contains(had, "picture=v1") || strings.Contains(has, "picture=v1") ||
		!strings.Contains(had, "avatar_id=sub-") || strings.Contains(has, "avatar_id=sub-") {
		t.Errorf("pictures: users = %v", after["users"])
	}
	if n := len(after["audit_events"]) - len(before["audit_events"]); n != 2 {
		t.Errorf("%d events in the audit log, want the leave and the link", n)
	}
	// The app's own admin alone is still signed in.
	if ss := after["sessions"]; len(ss) != 1 || !slices.Contains(before["sessions"], ss[0]) {
		t.Errorf("sessions = %v", ss)
	}
}

// sharesHold checks the links people were sent still work on app: their passwords, their limits, a download halfway.
func (l *leaving) sharesHold(app *testApp) {
	t := l.t
	t.Helper()
	l.recipient.base = app.publicURL
	song := app.recipient(t)
	want(t, "the open share", song.raw("POST", "/d/"+l.open.ID+"/unlock", nil, nil), http.StatusNoContent)
	if r := song.raw("GET", "/d/"+l.open.ID+"/file", nil, nil); r.status != http.StatusOK || string(r.body) != "la la" {
		t.Errorf("the open share: %d %q", r.status, r.body)
	}
	if r := l.recipient.raw("GET", "/d/"+l.film.ID+"/file", nil, map[string]string{"Range": "bytes=4-"}); r.status != http.StatusPartialContent || string(r.body) != "456789" {
		t.Errorf("the film, resumed: %d %q", r.status, r.body)
	}
	// That was the second and last of its downloads.
	want(t, "past the film's limit", app.recipient(t).raw("POST", "/d/"+l.film.ID+"/unlock", strings.NewReader(`{"password":"maple river"}`), nil),
		http.StatusNotFound, "not_found")
}

// withoutKipitid lets the admin, then members, back in to the accounts they had. It returns a recovery code of Ana's.
func (l *leaving) withoutKipitid(app *testApp, out string) string {
	t := l.t
	ana := choose(t, app, out, "")
	if u := me(t, ana); u.ID != l.ids["sub-ana"] || !u.admin() {
		t.Fatalf("ana is %+v", u)
	}
	code := secondFactor(t, ana)
	var people []struct {
		ID, Name, Email string
		Pending         bool
		BannedAt        *time.Time
		Groups          []string
	}
	want(t, "members", ana.do("GET", "/api/admin/users", nil, &people), http.StatusOK)
	var pending []string
	for _, p := range people {
		if p.Pending {
			pending = append(pending, p.Name)
		}
		if (p.BannedAt != nil) != (p.Name == "Eve") || slices.Contains(p.Groups, "admin") != (p.Name == "Ana" || p.Name == "Admin") {
			t.Errorf("%+v", p)
		}
	}
	slices.Sort(pending)
	if len(people) != 8 || !slices.Equal(pending, []string{"Bo", "Cy", "Di", "Eve", "Fay", "Oz"}) {
		t.Fatalf("%d people, pending %v", len(people), pending)
	}
	passwordLink := func(subject string) string {
		var made struct{ Link string }
		want(t, "password link", ana.do("POST", "/api/admin/users/"+l.ids[subject]+"/password-link", map[string]string{}, &made), http.StatusOK)
		return made.Link
	}
	bo := choose(t, app, passwordLink("sub-bo"), "")
	if u := me(t, bo); u.ID != l.ids["sub-bo"] {
		t.Errorf("bo is %+v", u)
	}
	want(t, "bo's upload, resumed", bo.raw("PATCH", l.upload, strings.NewReader(" world"), uploadAt("5")), http.StatusNoContent)
	if _, ok := app.hashed(bo)["holiday.mov"]; !ok {
		t.Error("bo's upload isn't in the library")
	}
	want(t, "bo's profile, his own now", bo.do("PATCH", "/api/me", map[string]any{"name": "Bobby"}, nil), http.StatusOK)
	cy := choose(t, app, passwordLink("sub-cy"), "sub-cy@kipitshare.test")
	if u := me(t, cy); u.ID != l.ids["sub-cy"] || u.Email != "sub-cy@kipitshare.test" {
		t.Errorf("cy is %+v", u)
	}
	eve := "/api/admin/users/" + l.ids["sub-eve"]
	want(t, "a link for someone banned", ana.do("POST", eve+"/password-link", map[string]string{}, nil), http.StatusConflict, "banned_user")
	// Lifting the ban gives a token back, as any ban here; Eve is banned again for what follows.
	want(t, "lift eve's ban", ana.do("DELETE", eve+"/ban", nil, nil), http.StatusNoContent)
	want(t, "eve's token, ban lifted", app.bot(t, l.tokens["sub-eve"].Secret).do("GET", "/api/v1/files", nil, nil), http.StatusOK)
	want(t, "ban eve", ana.do("PUT", eve+"/ban", map[string]string{"reason": "spam"}, nil), http.StatusNoContent)

	// Run again with kipitid out of the settings, the command gives a new link.
	t.Setenv("KIPITSHARE_DATA_DIR", filepath.Dir(l.path))
	t.Setenv("KIPITSHARE_APP_URL", appURL)
	// It keeps the audit log as long as the server does, and prunes it as the server would.
	old := accounts.AuditEvent{Kind: accounts.AuditSignInFailed, Email: "old@kipitshare.test", At: time.Now().AddDate(-2, 0, 0)}
	if err := app.st.Record(t.Context(), old); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		days string
		kept bool
	}{{"0", true}, {"", false}} {
		t.Setenv("KIPITSHARE_AUDIT_RETENTION_DAYS", c.days)
		if err := leaveCmd([]string{"sub-ana@kipitshare.test"}); err != nil {
			t.Errorf("run again: %v", err)
		}
		if log, err := app.st.ListAudit(t.Context(), accounts.AuditFilter{Email: old.Email}, "", 2); err != nil || (len(log) == 1) != c.kept {
			t.Errorf("retention %q: %d old events left (%v)", c.days, len(log), err)
		}
	}
	want(t, "ana, still in", ana.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	return code
}

// back connects kipitshare to the kipitid it left: the same people, each once.
func (l *leaving) back(code string) {
	t := l.t
	shares := rows(t, l.path)
	l.world = connectTo(t, l.k, l.app.restarted(t, withOIDC(l.k.Provider, false)))
	l.pull()
	for _, subject := range []string{"sub-oz", "sub-fay"} {
		if u := me(t, l.signInFrom(&clienttest.User{Subject: subject})); u.ID != l.ids[subject] || u.admin() {
			t.Errorf("%s is %+v", subject, u)
		}
	}
	for subject, code := range map[string]string{"sub-ana": code, "sub-bo": "", "sub-cy": ""} {
		if u := me(t, l.linkAt(subject, code)); u.ID != l.ids[subject] || u.admin() != (subject == "sub-ana") {
			t.Errorf("%s is %+v", subject, u)
		}
	}
	for subject, id := range l.ids {
		if u, err := l.bySubject(subject); err != nil || u.ID != id {
			t.Errorf("%s is %s, %v, was %s", subject, u.ID, err, id)
		}
	}
	after := rows(t, l.path)
	// kipitshare's own admin, the seven, and New, who came to kipitid since.
	if us := after["users"]; len(us) != 9 {
		t.Errorf("%d people: %v", len(us), us)
	}
	for _, name := range []string{"files", "shares", "share_files", "api_tokens"} {
		if !slices.Equal(after[name], shares[name]) {
			t.Errorf("coming back changed %s", name)
		}
	}
	l.tokensHold("back at kipitid", l.app)
	if u, _ := l.bySubject("sub-bo"); u.Name != "Bo" {
		t.Errorf("bo's profile isn't kipitid's again: %+v", u)
	}
}

// A sign-in from kipitid waiting for its second factor when kipitshare leaves lets no one in after.
func TestJourneyLeaveKipitidMidSignIn(t *testing.T) {
	alone := newTestApp(t)
	code := secondFactor(t, alone.join(t, alone.setUp(t), "sub-gil@kipitshare.test", "Gil"))
	k := clienttest.NewKipitid(t, "kipitshare", oidcSecret)
	l := &leaving{path: filepath.Join(alone.dir, "kipitshare.db"), world: connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))}
	l.signIn("sub-ana", "Ana")
	k.SetUser(kipitid.User{Subject: "sub-gil", Name: "Gil"})
	l.pull()
	k.SignIn(&clienttest.User{Subject: "sub-gil", Email: "sub-gil@kipitshare.test", Name: "Gil", Groups: []string{"kipitshare:admin"}})
	b := l.app.browser(t)
	b.visit(kipitid.StartPath)
	want(t, "link, before the second factor", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil), http.StatusAccepted)
	if _, err := l.leave("sub-ana@kipitshare.test", k.URL); err != nil {
		t.Fatal(err)
	}
	if r := b.do("POST", "/api/auth/mfa", map[string]string{"code": code}, nil); r.status < 400 {
		t.Errorf("the second factor, after leaving: %d %s", r.status, r)
	}
	want(t, "signed in from the kipitid left", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	if u, err := l.app.st.GetUserByEmail(t.Context(), "sub-gil@kipitshare.test"); err != nil || u.IsAdmin() {
		t.Errorf("gil = %+v, %v", u, err)
	}
}

// The command says how it's used, and makes no database where there is none.
func TestLeaveCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KIPITSHARE_DATA_DIR", dir)
	for _, args := range [][]string{nil, {"--help"}, {"a@b.c", "d@e.f"}, {"a@b.c"}} {
		if err := leaveCmd(args); err == nil {
			t.Errorf("%v: done", args)
		}
	}
	if fs, _ := filepath.Glob(dir + "/*"); len(fs) != 0 {
		t.Errorf("made %v", fs)
	}
}
