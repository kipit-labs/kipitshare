package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/config"
	"github.com/kipit-labs/kipitshare/internal/domain"
)

type sums struct {
	Unlocked bool
	SHA256   string
	Files    []struct{ Name, SHA256 string }
}

// hashed is the library as c lists it, once a scan's files all have their checksum: they come in the background, and a
// test comparing the database before and after something else has them there from the start.
func (a *testApp) hashed(c *client) map[string]domain.File {
	c.t.Helper()
	if err := a.scan(c.t.Context()); err != nil {
		c.t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); {
		lib := c.library()
		left := false
		for _, f := range lib {
			left = left || f.SHA256 == ""
		}
		if !left {
			return lib
		}
	}
	c.t.Fatal("files without a checksum")
	return nil
}

// A recipient checks what they received: the file's SHA-256 is there once they unlocked the share, the API has it too,
// and a file changed on the volume gets a new one, never the old.
func TestJourneyChecksums(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	film := filepath.Join(app.dir, "library", "film.mkv")
	put := func(path, body string) string {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256([]byte(body))
		return hex.EncodeToString(h[:])
	}
	scan := func() {
		t.Helper()
		if err := app.scan(t.Context()); err != nil {
			t.Fatal(err)
		}
		app.clock.add(10 * time.Second)
	}
	// computed is once the API gives film.mkv the checksum sum.
	computed := func(sum string) {
		t.Helper()
		got := ""
		for end := time.Now().Add(10 * time.Second); got != sum && time.Now().Before(end); {
			got = adm.library()["film.mkv"].SHA256
		}
		if got != sum {
			t.Fatalf("checksum %q, want %q", got, sum)
		}
	}

	first := put(film, "the film")
	other := put(filepath.Join(app.dir, "library", "notes.txt"), "notes")
	scan()
	scan() // listed
	scan() // hashed
	computed(first)

	var one, two share
	want(t, "share", adm.do("POST", "/api/v1/shares", map[string]any{"fileId": adm.library()["film.mkv"].ID, "password": "correct horse",
		"expiresIn": 3600}, &one), http.StatusCreated)
	info := func(c *client, id string) (s sums) {
		t.Helper()
		r := c.raw("GET", "/d/"+id+"/info", nil, nil)
		want(t, "info", r, http.StatusOK)
		if err := json.Unmarshal(r.body, &s); err != nil {
			t.Fatal(err)
		}
		if !s.Unlocked && strings.Contains(string(r.body), "sha256") {
			t.Errorf("a checksum before the password: %s", r.body)
		}
		return s
	}
	ana := app.recipient(t)
	info(ana, one.ID)
	want(t, "unlock", ana.raw("POST", "/d/"+one.ID+"/unlock", strings.NewReader(`{"password":"correct horse"}`), nil), http.StatusNoContent)
	if s := info(ana, one.ID); s.SHA256 != first {
		t.Errorf("unlocked: %+v", s)
	}
	info(app.recipient(t), one.ID) // still nothing for someone else

	// Replaced on the volume at the same size: the old checksum is gone at once, whatever the scan knows.
	next := put(film, "THE FILM")
	if s := info(ana, one.ID); s.SHA256 != "" {
		t.Errorf("stale: %+v", s)
	}
	if got := adm.library()["film.mkv"].SHA256; got != "" {
		t.Errorf("stale in the API: %q", got)
	}
	scan()
	computed(next)
	if s := info(ana, one.ID); s.SHA256 != next {
		t.Errorf("after the change: %+v", s)
	}

	// Kept over a restart; a share of several files gives each its own.
	app = app.restarted(t, func(*config.Config) {})
	adm.base = app.url
	computed(next)
	lib := adm.library()
	want(t, "share both", adm.do("POST", "/api/v1/shares", map[string]any{"fileIds": []string{lib["film.mkv"].ID, lib["notes.txt"].ID},
		"expiresIn": 3600}, &two), http.StatusCreated)
	bea := app.recipient(t)
	info(bea, two.ID)
	want(t, "unlock both", bea.raw("POST", "/d/"+two.ID+"/unlock", nil, nil), http.StatusNoContent)
	if s := info(bea, two.ID); len(s.Files) != 2 || s.Files[0].SHA256 != next || s.Files[1].SHA256 != other || s.SHA256 != "" {
		t.Errorf("both: %+v", s)
	}
}
