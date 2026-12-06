package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/config"
)

// libraryOf fills app's library with n small dropped files.
func libraryOf(t testing.TB, dir string, n int) {
	t.Helper()
	lib := filepath.Join(dir, "library")
	for i := range n {
		sub := filepath.Join(lib, fmt.Sprintf("folder %02d", i%40))
		if err := os.MkdirAll(sub, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, fmt.Sprintf("film %04d.mp4", i)), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// A pod scaled up for a download serves it at once: from wire() to the first answer on a library of 1000 files,
// listed and scanned again at start, takes under 2 s.
func TestStartUp(t *testing.T) {
	app := newTestApp(t)
	secret := newToken(t, app.setUp(t), "control panel").Secret
	libraryOf(t, app.dir, 1000)
	for range 2 { // seen, then settled: listed, as on any restart
		if err := app.scan(t.Context()); err != nil {
			t.Fatal(err)
		}
		app.clock.add(time.Minute)
	}

	start := time.Now()
	again := app.restarted(t, func(*config.Config) {})
	files := again.bot(t, secret).library()
	if took := time.Since(start); len(files) != 1000 || took > 2*time.Second {
		t.Errorf("%d files, first answer after %v", len(files), took)
	}
	t.Logf("start-up on 1000 files: %v", time.Since(start))
}
