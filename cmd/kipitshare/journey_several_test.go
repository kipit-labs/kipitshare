package main

import (
	"archive/tar"
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An admin copies a folder into the library and shares it whole; a recipient takes the archive with curl, broken off
// and resumed, then one file alone, and counts once.
func TestJourneySeveralFiles(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	lib := filepath.Join(app.dir, "library")
	for p, body := range map[string]string{"Holidays/day1/a.jpg": "aaa", "Holidays/day2/b.jpg": "bbbb", "Holidays/notes.txt": "n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(lib, p)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(lib, p), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := app.scan(t.Context()); err != nil {
			t.Fatal(err)
		}
		app.clock.add(10 * time.Second)
	}

	var sh struct {
		share
		Name  string
		Files []struct{ Path string }
	}
	want(t, "share the folder", adm.do("POST", "/api/v1/shares", map[string]any{"folder": "Holidays", "maxDownloads": 1,
		"expiresIn": 3600}, &sh), http.StatusCreated)
	if sh.Name != "Holidays" || len(sh.Files) != 3 || sh.Files[2].Path != "Holidays/notes.txt" {
		t.Fatalf("share: %+v", sh)
	}

	d := "/d/" + sh.ID
	ana := app.recipient(t)
	want(t, "unlock", ana.raw("POST", d+"/unlock", nil, nil), http.StatusNoContent)
	r := ana.raw("GET", d+"/file", nil, map[string]string{"Range": "bytes=0-99"})
	want(t, "archive cut short", r, http.StatusPartialContent)
	head := r.body
	r = ana.raw("GET", d+"/file", nil, map[string]string{"Range": "bytes=100-", "If-Range": r.header.Get("ETag")})
	want(t, "archive resumed", r, http.StatusPartialContent)
	if !strings.Contains(r.header.Get("Content-Disposition"), "Holidays.tar") {
		t.Errorf("archive name: %v", r.header)
	}
	tr := tar.NewReader(bytes.NewReader(append(head, r.body...)))
	var got []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		got = append(got, h.Name+"="+string(b))
	}
	if strings.Join(got, " ") != "Holidays/day1/a.jpg=aaa Holidays/day2/b.jpg=bbbb Holidays/notes.txt=n" {
		t.Errorf("archive: %v", got)
	}
	// The archive outgrows the server's write buffer: its last byte is here before the download is counted.
	s := adm.shares("ended")[sh.ID]
	for end := time.Now().Add(5 * time.Second); s.Downloads == 0 && time.Now().Before(end); {
		s = adm.shares("ended")[sh.ID]
	}
	if s.Downloads != 1 || s.EndReason != "limit" {
		t.Fatalf("after the archive: %+v", s)
	}

	// Its limit reached, the share still lets the recipient in take the files one by one.
	r = ana.raw("GET", d+"/files/1", nil, nil)
	if r.status != http.StatusOK || string(r.body) != "bbbb" {
		t.Errorf("one file: %d %q", r.status, r.body)
	}
	if s := adm.shares("all")[sh.ID]; s.Downloads != 1 {
		t.Errorf("counted again: %+v", s)
	}
	want(t, "next recipient", app.recipient(t).raw("POST", d+"/unlock", nil, nil), http.StatusNotFound, "not_found")

	// The folder is deleted whole: its files, its shares with them, its folders; then it is no more.
	want(t, "share again", adm.do("POST", "/api/v1/shares", map[string]any{"folder": "Holidays/day1", "expiresIn": 3600},
		&sh), http.StatusCreated)
	want(t, "delete the folder", adm.do("DELETE", "/api/v1/folders?path=Holidays", nil, nil), http.StatusNoContent)
	if s := adm.shares("ended")[sh.ID]; s.EndReason != "file_deleted" {
		t.Errorf("its share: %+v", s)
	}
	for p := range adm.library() {
		if strings.HasPrefix(p, "Holidays/") {
			t.Errorf("%s still listed", p)
		}
	}
	if _, err := os.Stat(filepath.Join(lib, "Holidays")); !os.IsNotExist(err) {
		t.Errorf("the folder is still on the disk: %v", err)
	}
	want(t, "deleted twice", adm.do("DELETE", "/api/v1/folders?path=Holidays", nil, nil), http.StatusNotFound, "not_found")
}
