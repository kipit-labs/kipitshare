package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

var _ domain.TokenRepository = (*Store)(nil)

type tokenRow struct {
	bun.BaseModel `bun:"table:api_tokens,alias:t"`

	ID         string `bun:"id,pk"`
	UserID     string
	Name       string
	TokenHash  string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	UserName   string `bun:",scanonly"`
}

func (s *Store) AddToken(ctx context.Context, t domain.Token, hash string) error {
	row := tokenRow{ID: t.ID, UserID: t.UserID, Name: t.Name, TokenHash: hash, CreatedAt: stamp(t.CreatedAt)}
	_, err := s.db.NewInsert().Model(&row).Exec(ctx)
	return mapErr(err)
}

func (s *Store) ListTokens(ctx context.Context) ([]domain.Token, error) {
	var rows []tokenRow
	err := s.db.NewSelect().Model(&rows).ColumnExpr("t.*, u.name AS user_name").Join("JOIN users AS u ON u.id = t.user_id").
		Order("t.created_at DESC", "t.id DESC").Scan(ctx)
	out := make([]domain.Token, len(rows))
	for i, r := range rows {
		out[i] = domain.Token{ID: r.ID, Name: r.Name, UserID: r.UserID, UserName: r.UserName, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt}
	}
	return out, mapErr(err)
}

func (s *Store) DeleteToken(ctx context.Context, id string) error {
	return affected(s.db.NewDelete().Model((*tokenRow)(nil)).Where("id = ?", id).Exec(ctx))
}

func (s *Store) TokenUser(ctx context.Context, hash string, at time.Time) (string, error) {
	var userID string
	err := s.db.NewUpdate().Model((*tokenRow)(nil)).Set("last_used_at = ?", stamp(at)).
		Where("token_hash = ? AND user_id IN (SELECT id FROM users WHERE banned_at IS NULL AND kipitid_banned = 0)", hash).
		Returning("user_id").Scan(ctx, &userID)
	return userID, mapErr(err)
}
