package main

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/config"
	"github.com/kipit-labs/kipitshare/internal/domain"
)

// raw sends body with header, as a script or the tus client does.
func (c *client) raw(method, path string, body io.Reader, header map[string]string) response {
	c.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, c.base+path, body)
	if err != nil {
		c.t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return response{status: res.StatusCode, body: b, header: res.Header}
}

func (c *client) library() map[string]domain.File {
	c.t.Helper()
	var list []domain.File
	want(c.t, "list", c.do("GET", "/api/v1/files", nil, &list), http.StatusOK)
	m := map[string]domain.File{}
	for _, f := range list {
		m[f.Path] = f
	}
	return m
}

// An admin fills the library three ways: a resumable upload from the browser, broken off and resumed; one
// streaming POST from a script; a file copied onto the volume. A file gone from the disk shows as missing until it
// comes back. Nobody reaches out of the library.
func TestJourneyLibrary(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	tusHdr := func(offset int) map[string]string {
		return map[string]string{"Tus-Resumable": "1.0.0", "Content-Type": "application/offset+octet-stream", "Upload-Offset": strconv.Itoa(offset)}
	}

	r := adm.raw("POST", "/api/v1/uploads", nil, map[string]string{"Tus-Resumable": "1.0.0", "Upload-Length": "11",
		"Upload-Metadata": "filename " + base64.StdEncoding.EncodeToString([]byte("holiday.mov"))})
	want(t, "create upload", r, http.StatusCreated)
	loc := r.header.Get("Location")
	want(t, "first chunk", adm.raw("PATCH", loc, strings.NewReader("hello"), tusHdr(0)), http.StatusNoContent)

	// The browser reloads: the upload is still there, and goes on from where it stopped, even after a restart.
	app = app.restarted(t, func(*config.Config) {})
	adm.base = app.url
	r = adm.raw("HEAD", loc, nil, map[string]string{"Tus-Resumable": "1.0.0"})
	if r.status != http.StatusOK || r.header.Get("Upload-Offset") != "5" {
		t.Fatalf("resume: %d %v", r.status, r.header)
	}
	want(t, "stale offset", adm.raw("PATCH", loc, strings.NewReader("hello world"), tusHdr(0)), http.StatusConflict, "offset_mismatch")
	r = adm.raw("PATCH", loc, strings.NewReader(" world"), tusHdr(5))
	want(t, "last chunk", r, http.StatusNoContent)
	if r.header.Get("Kipitshare-File") == "" {
		t.Error("no file id once whole")
	}

	want(t, "script upload", adm.raw("POST", "/api/v1/files?name=notes.txt", strings.NewReader("notes"), nil), http.StatusCreated)
	want(t, "out of the library", adm.raw("POST", "/api/v1/files?name=..%2F..%2Fetc%2Fpasswd", strings.NewReader("x"), nil),
		http.StatusBadRequest, "invalid_name")

	// Copied onto the volume: listed once it stopped changing, and not a symlink pointing out.
	lib := filepath.Join(app.dir, "library")
	if err := os.WriteFile(filepath.Join(lib, "dropped.iso"), []byte("iso"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(lib, "passwd")); err != nil {
		t.Fatal(err)
	}
	scan := func() {
		t.Helper()
		if err := app.scan(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	scan()
	if _, ok := adm.library()["dropped.iso"]; ok {
		t.Fatal("a file still being copied is listed")
	}
	app.clock.add(10 * time.Second)
	scan()
	files := adm.library()
	if len(files) != 3 || files["dropped.iso"].Origin != domain.OriginDrop || files["holiday.mov"].Size != 11 || files["notes.txt"].Size != 5 {
		t.Fatalf("library: %+v", files)
	}

	moved := filepath.Join(app.dir, "moved.iso")
	if err := os.Rename(filepath.Join(lib, "dropped.iso"), moved); err != nil {
		t.Fatal(err)
	}
	scan()
	if adm.library()["dropped.iso"].MissingAt == nil {
		t.Error("a file gone from the disk isn't missing")
	}
	if err := os.Rename(moved, filepath.Join(lib, "dropped.iso")); err != nil {
		t.Fatal(err)
	}
	scan()
	if f := adm.library()["dropped.iso"]; f.MissingAt != nil || f.ID != files["dropped.iso"].ID {
		t.Errorf("back on the disk: %+v", f)
	}

	want(t, "delete", adm.do("DELETE", "/api/v1/files/"+files["notes.txt"].ID, nil, nil), http.StatusNoContent)
	if _, err := os.Stat(filepath.Join(lib, "notes.txt")); !os.IsNotExist(err) {
		t.Errorf("deleted file still on the disk: %v", err)
	}
	if _, ok := adm.library()["notes.txt"]; ok {
		t.Error("deleted file still listed")
	}
}
