package main

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
)

// pictured is a user as their own and the admins' JSON shows them.
type pictured struct {
	ID, Email, Picture, AvatarID string
}

func pictureOf(t *testing.T, c *client) pictured {
	t.Helper()
	var u pictured
	want(t, "me", c.do("GET", "/api/me", nil, &u), http.StatusOK)
	return u
}

// The picture someone has at kipitid comes with the sync, for them and for the admins, and goes with it.
func TestJourneyPictures(t *testing.T) {
	w := connected(t)
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Picture: "v1"})
	ana := w.signInFrom(&clienttest.User{Subject: "sub-ana", Groups: []string{"kipitshare:admin"}, AMR: []string{"pwd", "mfa"}})
	bo := w.signIn("sub-bo", "Bo")
	w.pull()
	her := pictureOf(t, ana)
	if her.Picture != "v1" || pictureOf(t, bo).Picture != "" {
		t.Fatalf("ana's picture = %+v", her)
	}
	var people []pictured
	want(t, "the admins' people", ana.do("GET", "/api/admin/users", nil, &people), http.StatusOK)
	if len(people) != 2 || people[0].Picture+people[1].Picture != "v1" {
		t.Errorf("people = %+v", people)
	}
	at := "/api/social/people/" + her.ID + "/picture"
	r := bo.do("GET", at+"?v=v1", nil, nil)
	if r.status != http.StatusOK || r.String() != string(clienttest.Picture("v1")) || r.header.Get("Content-Type") != "image/jpeg" {
		t.Errorf("ana's picture: %d %s %v", r.status, r, r.header)
	}
	for name, path := range map[string]string{"no version": at, "another version": at + "?v=v0", "nobody's": "/api/social/people/nobody/picture?v=v1"} {
		want(t, name, bo.do("GET", path, nil, nil), http.StatusNotFound, "not_found")
	}

	// She leaves kipitshare: a person of kipitid's still, she comes back with it.
	want(t, "ana is no admin at kipitid", ana.do("DELETE", "/api/me", map[string]string{}, nil), http.StatusConflict)
	w.k.SetUser(kipitid.User{Subject: "sub-bo", Name: "Bo", Picture: "b1"})
	w.pull()
	want(t, "bo leaves", bo.do("DELETE", "/api/me", map[string]string{}, nil), http.StatusNoContent)
	if got := pictureOf(t, w.signInFrom(&clienttest.User{Subject: "sub-bo"})); got.Picture != "b1" {
		t.Errorf("bo, back = %+v", got)
	}

	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana"})
	w.pull()
	if got := pictureOf(t, ana); got.Picture != "" {
		t.Errorf("her picture removed: %+v", got)
	}
	want(t, "the old one", bo.do("GET", at+"?v=v1", nil, nil), http.StatusUnauthorized)
	want(t, "the old one", ana.do("GET", at+"?v=v1", nil, nil), http.StatusNotFound, "not_found")
}

// The generated avatar is drawn from the person's id at kipitid, the same in every app: the sync brings it, leaving
// kipitshare keeps it, and a start fills it in a database synced before it was kept.
func TestJourneyAvatarIDs(t *testing.T) {
	w := connected(t)
	ana := w.signInFrom(&clienttest.User{Subject: "sub-ana", Groups: []string{"kipitshare:admin"}, AMR: []string{"pwd", "mfa"}})
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana"})
	bo := w.signIn("sub-bo", "Bo")
	w.pull()
	check := func(when string) {
		t.Helper()
		var people []pictured
		want(t, "the admins' people", ana.do("GET", "/api/admin/users", nil, &people), http.StatusOK)
		if len(people) != 2 {
			t.Fatalf("%s: people = %+v", when, people)
		}
		for _, p := range append(people, pictureOf(t, ana)) {
			if p.AvatarID+"@kipitshare.test" != p.Email {
				t.Errorf("%s: %+v", when, p)
			}
		}
	}
	check("synced")
	want(t, "bo leaves", bo.do("DELETE", "/api/me", map[string]string{}, nil), http.StatusNoContent)
	w.signInFrom(&clienttest.User{Subject: "sub-bo"})
	check("bo back")

	db, err := sql.Open("sqlite", filepath.Join(w.app.dir, "kipitshare.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "UPDATE users SET avatar_id = ''"); err != nil {
		t.Fatal(err)
	}
	w.app.restarted(t, withOIDC(w.k.Provider, false))
	if u, err := w.bySubject("sub-ana"); err != nil || u.AvatarID != "sub-ana" {
		t.Errorf("restarted: %+v, %v", u, err)
	}
}

// Another provider's subject can be an email: nobody's avatar id is one.
func TestJourneyNoAvatarIDElsewhere(t *testing.T) {
	idp := clienttest.New(t, "kipitshare", oidcSecret)
	app := newTestAppWith(t, withOIDC(idp, false))
	idp.SignIn(&clienttest.User{Subject: "ana@elsewhere.test", Email: "ana@kipitshare.test", Name: "Ana"})
	ana := app.browser(t)
	ana.visit(kipitid.StartPath)
	if u := pictureOf(t, ana); u.Email == "" || u.AvatarID != "" {
		t.Errorf("ana = %+v", u)
	}
}

// Without kipitid nobody has a picture, and the route says so.
func TestJourneyNoPictures(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	u := pictureOf(t, adm)
	if u.Picture != "" || u.AvatarID != "" {
		t.Errorf("picture = %+v", u)
	}
	want(t, "a picture", adm.do("GET", "/api/social/people/"+u.ID+"/picture?v=v1", nil, nil), http.StatusNotFound, "not_found")
}

// A block made in another app changes nothing here, for either of them: what kipitshare shows is everyone's, never one
// person's to another, and nobody is notified of anyone. It doesn't stall the sync.
func TestJourneyBlockChangesNothing(t *testing.T) {
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*client{ana, bo} {
		name := pictureOf(t, c).ID
		var f struct{ ID string }
		want(t, "a file", c.raw("POST", "/api/v1/files?name="+name, nil, nil), http.StatusCreated)
		f.ID = c.library()[name].ID
		var sh share
		want(t, "a share", c.do("POST", "/api/v1/shares", map[string]any{"fileId": f.ID, "password": "maple", "expiresIn": 86400}, &sh), http.StatusCreated)
		want(t, "an edit", c.do("PATCH", "/api/v1/shares/"+sh.ID, map[string]any{"maxDownloads": 5}, nil), http.StatusOK)
	}
	w.pull()
	seen := func() map[string]string {
		m := map[string]string{}
		for who, c := range map[string]*client{"ana": ana, "bo": bo} {
			for _, p := range []string{"/api/me", "/api/v1/files", "/api/v1/uploads", "/api/v1/shares", "/api/v1/shares?state=active", "/api/v1/history", "/api/v1/tokens"} {
				r := c.do("GET", p, nil, nil)
				want(t, p, r, http.StatusOK)
				m[who+" "+p] = r.String()
			}
		}
		return m
	}
	before := seen()
	if err := w.k.Block("sub-ana", "sub-bo"); err != nil {
		t.Fatal(err)
	}
	w.pull()
	w.k.NewEpoch() // the same from a snapshot
	w.pull()
	for what, got := range seen() {
		if got != before[what] {
			t.Errorf("%s = %s\nwas %s", what, got, before[what])
		}
	}
	if err := w.k.Unblock("sub-ana", "sub-bo"); err != nil {
		t.Fatal(err)
	}
	w.pull()
}
