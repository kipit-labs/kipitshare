// Package tokens keeps the API tokens: made in the admin app, used by scripts on files, uploads and shares.
package tokens

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/ids"
)

// prefix starts every secret, so a leaked one is recognisable (and secret scanners can match it).
const prefix = "ks_"

var (
	ErrInvalidToken = domain.Coded(domain.ErrUnauthorized, "invalid_token", "no such API token, or it was revoked")
	ErrTokenName    = domain.Coded(domain.ErrInvalid, "invalid_token_name", "a token's name is 1 to 64 characters")
)

type Service struct {
	repo  domain.TokenRepository
	clock domain.Clock
}

func NewService(repo domain.TokenRepository, clock domain.Clock) *Service {
	return &Service{repo: repo, clock: clock}
}

func digest(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// Create makes a token acting as userID; its secret is returned here only.
func (s *Service) Create(ctx context.Context, userID, name string) (domain.Token, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return domain.Token{}, "", ErrTokenName
	}
	t := domain.Token{ID: ids.New(), Name: name, UserID: userID, CreatedAt: s.clock.Now()}
	secret := prefix + ids.Secret(32)
	return t, secret, s.repo.AddToken(ctx, t, digest(secret))
}

// List is every token, newest first.
func (s *Service) List(ctx context.Context) ([]domain.Token, error) { return s.repo.ListTokens(ctx) }

// Revoke deletes a token: its next request is refused.
func (s *Service) Revoke(ctx context.Context, id string) error { return s.repo.DeleteToken(ctx, id) }

// User is who secret acts as, its use recorded; ErrInvalidToken for an unknown or revoked one, or a banned user's.
func (s *Service) User(ctx context.Context, secret string) (string, error) {
	if !strings.HasPrefix(secret, prefix) {
		return "", ErrInvalidToken
	}
	u, err := s.repo.TokenUser(ctx, digest(secret), s.clock.Now())
	if domain.IsKind(err, domain.ErrNotFound) {
		return "", ErrInvalidToken
	}
	return u, err
}
