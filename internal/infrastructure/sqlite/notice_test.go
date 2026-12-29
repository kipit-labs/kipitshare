package sqlite

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// A share keeps whether its creator wants a notice: off unless asked, and an edit changes it.
func TestNotifyOnDownload(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	f := addFile(t, s, "F")
	if sh := addShare(t, s, domain.Share{ID: "off", FileID: f.ID}); sh.NotifyOnDownload {
		t.Error("on by default")
	}
	was := addShare(t, s, domain.Share{ID: "on", FileID: f.ID, NotifyOnDownload: true})
	if !was.NotifyOnDownload {
		t.Fatal("not kept")
	}
	sh := was
	sh.NotifyOnDownload = false
	if err := s.UpdateShare(ctx, sh, was); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetShare(ctx, "on"); got.NotifyOnDownload {
		t.Error("still on after the edit")
	}
}

// The migration's Down takes the column away and its Up brings it back, off, with the shares kept.
func TestNotifyOnDownloadDown(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "k.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	addShare(t, s, domain.Share{ID: "sh", FileID: addFile(t, s, "F").ID, NotifyOnDownload: true})
	fsys, _ := fs.Sub(migrations, "migrations")
	p, err := goose.NewProvider(goose.DialectSQLite3, s.db.DB, fsys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "SELECT notify_on_download FROM shares"); err == nil {
		t.Error("the column is still there")
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if sh, err := s.GetShare(ctx, "sh"); err != nil || sh.NotifyOnDownload {
		t.Errorf("after down and up: %+v %v", sh, err)
	}
}
