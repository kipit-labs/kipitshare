package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

func TestFiles(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	t0 := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	a := domain.File{ID: "01A", Path: "films/a.mkv", Size: 5, MTime: t0, Origin: domain.OriginDrop, CreatedAt: t0}
	b := domain.File{ID: "01B", Path: "b.mp4", Size: 7, MTime: t0, Origin: domain.OriginUpload, CreatedAt: t0.Add(time.Minute)}
	for _, f := range []domain.File{a, b} {
		if err := s.AddFile(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddFile(ctx, domain.File{ID: "01C", Path: "b.mp4", MTime: t0, Origin: domain.OriginDrop, CreatedAt: t0}); !domain.IsKind(err, domain.ErrConflict) {
		t.Errorf("a second file on a path: %v", err)
	}
	list, err := s.ListFiles(ctx)
	if err != nil || len(list) != 2 || list[0].ID != "01B" || list[1].Path != "films/a.mkv" || list[1].Origin != domain.OriginDrop {
		t.Fatalf("ListFiles = %+v, %v", list, err)
	}
	gone := t0.Add(time.Hour)
	if err := s.SetMissing(ctx, "01A", &gone); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.GetFile(ctx, "01A"); f.MissingAt == nil || !f.MissingAt.Equal(gone) {
		t.Errorf("missing: %+v", f)
	}
	if err := s.SetMissing(ctx, "01A", nil); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.GetFile(ctx, "01A"); f.MissingAt != nil {
		t.Errorf("back: %+v", f)
	}
	if err := s.SetSHA256(ctx, "01B", "abc", "v1"); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.GetFile(ctx, "01B"); f.SHA256 != "abc" || f.SHA256Of != "v1" {
		t.Errorf("checksum: %+v", f)
	}
	if err := s.DeleteFile(ctx, "01B", gone); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetFile(ctx, "01B"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("deleted file read: %v", err)
	}
	if err := s.DeleteFile(ctx, "01B", gone); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
	// The path is free again once its file is deleted.
	if err := s.AddFile(ctx, domain.File{ID: "01D", Path: "b.mp4", MTime: t0, Origin: domain.OriginDrop, CreatedAt: t0}); err != nil {
		t.Errorf("the path of a deleted file: %v", err)
	}
	if err := s.SetSHA256(ctx, "01B", "abc", "v1"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("the checksum of a deleted file: %v", err)
	}
	if err := s.SetMissing(ctx, "nope", nil); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("SetMissing(unknown): %v", err)
	}
}

func TestUploads(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	u, err := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "a@b.c", Name: "A", PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	up := domain.Upload{ID: "01U", OwnerID: u.ID, Name: "a.mp4", Length: 10, CreatedAt: t0, UpdatedAt: t0}
	if err := s.AddUpload(ctx, up); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchUpload(ctx, "01U", t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUpload(ctx, "01U")
	if err != nil || got.Name != "a.mp4" || got.Length != 10 || got.OwnerID != u.ID || !got.UpdatedAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("GetUpload = %+v, %v", got, err)
	}
	for owner, n := range map[string]int{u.ID: 1, "": 1, "someone": 0} {
		if list, err := s.ListUploads(ctx, owner); err != nil || len(list) != n {
			t.Errorf("ListUploads(%q) = %v, %v", owner, list, err)
		}
	}
	if err := s.DeleteUpload(ctx, "01U"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetUpload(ctx, "01U"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("deleted upload: %v", err)
	}
	if err := s.TouchUpload(ctx, "01U", t0); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("TouchUpload(gone): %v", err)
	}
}
