package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// An edit writes what it changes with its events, unless a download counted or the share ended since it was read.
func TestUpdateShare(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	f := addFile(t, s, "F")
	one := 1
	was := addShare(t, s, domain.Share{ID: "sh", FileID: f.ID, MaxDownloads: &one, PasswordHash: "h", Password: "pw"})
	dlSession(t, s, "S", "sh", t0.Add(time.Hour))

	sh := was
	at, three := t0.Add(time.Minute), 3
	sh.DisplayName, sh.MaxDownloads, sh.ExpiresAt, sh.LockedAt = "Trip", &three, t0.Add(48*time.Hour), &at
	if err := s.UpdateShare(ctx, sh, was, domain.Event{Kind: domain.EventEdited, ShareID: "sh", Detail: "Ana", At: at}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetShare(ctx, "sh")
	if got.Name() != "Trip" || *got.MaxDownloads != 3 || !got.ExpiresAt.Equal(t0.Add(48*time.Hour)) || !got.LockedAt.Equal(at) ||
		got.Password != "pw" || got.PasswordHash != "h" {
		t.Errorf("updated: %+v", got)
	}
	if k := kinds(t, s); !slices.Contains(k, "edited") {
		t.Errorf("events: %v", k)
	}

	// A download counted since: the edit read a stale share.
	if _, err := sendAll(ctx, s, "S", "sh", at); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateShare(ctx, sh, was); !domain.IsKind(err, domain.ErrConflict) {
		t.Errorf("stale downloads: %v", err)
	}
	was, _ = s.GetShare(ctx, "sh")
	if err := s.EndShare(ctx, "sh", domain.EndRevoked, at); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateShare(ctx, was, was); !domain.IsKind(err, domain.ErrConflict) {
		t.Errorf("ended since: %v", err)
	}
	_ = s.Close()
	if err := s.UpdateShare(ctx, was, was); err == nil || domain.IsKind(err, domain.ErrConflict) {
		t.Errorf("closed database: %v", err)
	}
}
