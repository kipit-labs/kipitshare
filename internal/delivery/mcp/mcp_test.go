package mcp

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/argon2"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/files"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitshare/internal/usecase/library"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
)

// An agent reads what it can act on; what failed inside is logged, and never told.
func TestExplain(t *testing.T) {
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	for name, tt := range map[string]struct {
		ctx    context.Context
		err    error
		want   string
		logged bool
	}{
		"its input":      {err: inputError("days is 1 to 365"), want: "days is 1 to 365"},
		"a coded error":  {err: fmt.Errorf("edit: %w", shares.ErrNotYourShare), want: shares.ErrNotYourShare.Msg},
		"another share":  {err: shares.ErrNoSuchShare, want: shares.ErrNoSuchShare.Msg},
		"the agent left": {ctx: gone, err: errors.New("interrupted"), want: context.Canceled.Error()},
		"a failure":      {err: errors.New("disk /data is full"), want: "kipitshare failed: try again later", logged: true},
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			got := (&tools{log: slog.New(slog.NewTextHandler(&log, nil))}).explain(ctx, "end_share", tt.err)
			if got.Error() != tt.want || strings.Contains(log.String(), tt.err.Error()) != tt.logged {
				t.Errorf("told %q, logged %q", got, log.String())
			}
		})
	}
}

// newTools are the tools over a new database at path, with its one person.
func newTools(t *testing.T) (tl *tools, st *sqlite.Store, me domain.User, path string) {
	t.Helper()
	dir := t.TempDir()
	path = filepath.Join(dir, "kipitshare.db")
	st, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	vol, err := files.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = vol.Close() })
	me, err = st.CreateUser(t.Context(), domain.User{Account: accounts.Account{Email: "ana@kipitshare.test", Name: "Ana", PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	lib := library.NewService(st, vol, domain.SystemClock{}, slog.New(slog.DiscardHandler))
	return &tools{Services: Services{Library: lib, Shares: shares.NewService(st, st, lib, vol, argon2.Hasher{}, domain.SystemClock{},
		slog.New(slog.DiscardHandler), "https://get.example.com", "https://share.example.com", nil)}, appURL: "https://share.example.com",
		log: slog.New(slog.DiscardHandler)}, st, me, path
}

// A long library comes in pages, by folder and by name; a share of many files names the first ones and says how many.
func TestPages(t *testing.T) {
	tl, st, me, _ := newTools(t)
	at := time.Now().Add(-time.Hour)
	for i := range 230 {
		dir := "films"
		if i >= 210 {
			dir = "filmsold"
		}
		if err := st.AddFile(t.Context(), domain.File{ID: fmt.Sprintf("%03d", i), Path: fmt.Sprintf("%s/Clip %03d.mkv", dir, i), MTime: at, CreatedAt: at,
			Origin: domain.OriginDrop}); err != nil {
			t.Fatal(err)
		}
	}
	seen, skip := map[string]bool{}, 0
	for _, want := range []int{100, 200, 0} {
		out, err := tl.listFiles(t.Context(), me, filesIn{Folder: "/films/", Query: "CLIP", Skip: skip})
		if err != nil || out.Total != 210 || out.Next != want {
			t.Fatalf("from %d: total %d, next %d, %v", skip, out.Total, out.Next, err)
		}
		for _, f := range out.Files {
			seen[f.Path] = true
		}
		skip = out.Next
	}
	if len(seen) != 210 {
		t.Errorf("%d files over the pages", len(seen))
	}
	for _, skip := range []int{-5, 1000} {
		if _, err := tl.listFiles(t.Context(), me, filesIn{Skip: skip}); err != nil {
			t.Errorf("from %d: %v", skip, err)
		}
	}
	sh, err := tl.createShare(t.Context(), me, createIn{Folder: "films"})
	if err != nil || sh.FileCount != 210 || len(sh.Files) != 20 || sh.Name != "films" {
		t.Errorf("a share of a folder: %+v, %v", sh, err)
	}
}

// With its table gone, a tool fails rather than answer part of the truth.
func TestToolsStorageDown(t *testing.T) {
	tl, _, me, path := newTools(t)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "PRAGMA foreign_keys = OFF; DROP TABLE share_files; DROP TABLE shares; DROP TABLE events"); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"list_files":    func() error { _, err := tl.listFiles(t.Context(), me, filesIn{}); return err },
		"list_shares":   func() error { _, err := tl.listShares(t.Context(), me, sharesIn{}); return err },
		"list_activity": func() error { _, err := tl.listActivity(t.Context(), me, activityIn{}); return err },
		"update_share":  func() error { _, err := tl.updateShare(t.Context(), me, updateIn{ID: "x"}); return err },
		"end_share":     func() error { _, err := tl.endShare(t.Context(), me, endIn{ID: "x"}); return err },
	} {
		if err := call(); err == nil || errors.Is(err, shares.ErrNoSuchShare) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
