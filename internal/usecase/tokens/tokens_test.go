package tokens

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

type clock struct{ t time.Time }

func (c clock) Now() time.Time { return c.t }

// fakeRepo keeps tokens by hash in memory.
type fakeRepo struct {
	byHash map[string]domain.Token
	used   map[string]time.Time
}

func (f *fakeRepo) AddToken(_ context.Context, t domain.Token, hash string) error {
	f.byHash[hash] = t
	return nil
}

func (f *fakeRepo) ListTokens(context.Context) ([]domain.Token, error) {
	var out []domain.Token
	for _, t := range f.byHash {
		out = append(out, t)
	}
	return out, nil
}

func (f *fakeRepo) DeleteToken(_ context.Context, id string) error {
	for h, t := range f.byHash {
		if t.ID == id {
			delete(f.byHash, h)
			return nil
		}
	}
	return domain.ErrNotFound
}

func (f *fakeRepo) TokenUser(_ context.Context, hash string, at time.Time) (string, error) {
	t, ok := f.byHash[hash]
	if !ok {
		return "", domain.ErrNotFound
	}
	f.used[hash] = at
	return t.UserID, nil
}

func TestTokens(t *testing.T) {
	ctx := context.Background()
	repo := &fakeRepo{byHash: map[string]domain.Token{}, used: map[string]time.Time{}}
	now := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	s := NewService(repo, clock{now})

	for _, name := range []string{"", "   ", strings.Repeat("x", 65)} {
		if _, _, err := s.Create(ctx, "U1", name); !domain.IsKind(err, domain.ErrInvalid) {
			t.Errorf("Create(%q): %v", name, err)
		}
	}
	tok, secret, err := s.Create(ctx, "U1", "  converter ")
	if err != nil {
		t.Fatal(err)
	}
	// ks_ and 32 random bytes in base64url: 43 characters.
	if !strings.HasPrefix(secret, "ks_") || len(secret) != 3+43 || tok.Name != "converter" || tok.UserID != "U1" || !tok.CreatedAt.Equal(now) {
		t.Errorf("made %+v, %q", tok, secret)
	}
	for h := range repo.byHash {
		if strings.Contains(h, secret) || len(h) != 64 {
			t.Errorf("kept %q: not a SHA-256 of the secret", h)
		}
	}
	if u, err := s.User(ctx, secret); err != nil || u != "U1" {
		t.Errorf("User = %q, %v", u, err)
	}
	for _, bad := range []string{"", "ks_", "nope", secret + "x", strings.TrimPrefix(secret, "ks_")} {
		if _, err := s.User(ctx, bad); !domain.IsKind(err, domain.ErrUnauthorized) || ErrInvalidToken.Code != "invalid_token" {
			t.Errorf("User(%q): %v", bad, err)
		}
	}
	if err := s.Revoke(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.User(ctx, secret); !domain.IsKind(err, domain.ErrUnauthorized) {
		t.Errorf("revoked: %v", err)
	}
}
