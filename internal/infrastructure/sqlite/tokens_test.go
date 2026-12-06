package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

func TestTokens(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	u, err := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "a@b.c", Name: "Ada", PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"converter", "backup"} {
		if err := s.AddToken(ctx, domain.Token{ID: "T" + name, Name: name, UserID: u.ID, CreatedAt: t0.Add(time.Duration(i) * time.Minute)}, "hash-"+name); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddToken(ctx, domain.Token{ID: "Tdup", Name: "dup", UserID: u.ID, CreatedAt: t0}, "hash-backup"); !domain.IsKind(err, domain.ErrConflict) {
		t.Errorf("same hash twice: %v", err)
	}

	used := t0.Add(time.Hour)
	if id, err := s.TokenUser(ctx, "hash-converter", used); err != nil || id != u.ID {
		t.Fatalf("TokenUser = %q, %v", id, err)
	}
	if _, err := s.TokenUser(ctx, "hash-nope", used); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("unknown hash: %v", err)
	}
	list, err := s.ListTokens(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListTokens = %+v, %v", list, err)
	}
	if list[0].Name != "backup" || list[1].Name != "converter" || list[1].UserName != "Ada" || list[1].LastUsedAt == nil ||
		!list[1].LastUsedAt.Equal(used) || list[0].LastUsedAt != nil {
		t.Errorf("listed %+v", list)
	}

	if err := s.DeleteToken(ctx, "Tbackup"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteToken(ctx, "Tbackup"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("revoked twice: %v", err)
	}
	if _, err := s.TokenUser(ctx, "hash-backup", used); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("revoked token: %v", err)
	}

	// A ban here or at kipitid stops the user's tokens; the account going takes them with it.
	for _, set := range []string{"banned_at = '2026-12-05T10:00:00Z'", "kipitid_banned = 1"} {
		if _, err := s.db.NewRaw("UPDATE users SET "+set+" WHERE id = ?", u.ID).Exec(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := s.TokenUser(ctx, "hash-converter", used); !domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("%s: %v", set, err)
		}
		if _, err := s.db.NewRaw("UPDATE users SET banned_at = NULL, kipitid_banned = 0 WHERE id = ?", u.ID).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteUser(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := s.ListTokens(ctx); err != nil || len(list) != 0 {
		t.Errorf("after the account went: %+v, %v", list, err)
	}
}
