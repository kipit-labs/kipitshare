package domain

import (
	"context"
	"time"
)

// Token is an API token: files, uploads and shares for scripts, acting as the user who made it. Its secret is shown
// once, at creation; only its SHA-256 is kept.
type Token struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	UserID     string     `json:"userId"`
	UserName   string     `json:"userName"` // who made it, as listed
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

// TokenRepository keeps the API tokens.
type TokenRepository interface {
	// AddToken keeps t, found later by hash, the SHA-256 of its secret.
	AddToken(ctx context.Context, t Token, hash string) error
	// ListTokens is every token, newest first, with its maker's name.
	ListTokens(ctx context.Context) ([]Token, error)
	// DeleteToken revokes token id: ErrNotFound for none.
	DeleteToken(ctx context.Context, id string) error
	// TokenUser is the user of the token whose secret hashes to hash, its use at at recorded: ErrNotFound for no such
	// token, or one whose user is banned (here or at kipitid).
	TokenUser(ctx context.Context, hash string, at time.Time) (string, error)
}
