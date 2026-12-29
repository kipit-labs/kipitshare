package sqlite

import (
	"context"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitid/accounts"
)

var _ accounts.AgentRepo = (*Store)(nil)

type agentRow struct {
	bun.BaseModel `bun:"table:agents,alias:agent"`

	ID       string `bun:"id,pk"`
	UserID   string
	ClientID string
	Name     string
	Host     string
	// Scopes is space-separated.
	Scopes     string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	ExpiresAt  time.Time
}

func (r agentRow) domain() accounts.Agent {
	return accounts.Agent{ID: r.ID, UserID: r.UserID, ClientID: r.ClientID, Name: r.Name, Host: r.Host,
		Scopes: strings.Fields(r.Scopes), CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt, ExpiresAt: r.ExpiresAt}
}

type agentTokenRow struct {
	bun.BaseModel `bun:"table:agent_tokens,alias:agent_token"`

	TokenHash string `bun:"token_hash,pk"`
	AgentID   string
	Refresh   bool
	ExpiresAt time.Time
	UsedAt    *time.Time
}

func (s *Store) CreateAgent(ctx context.Context, a accounts.Agent) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewDelete().Model((*agentRow)(nil)).Where("expires_at <= ?", now()).Exec(ctx); err != nil {
			return mapErr(err)
		}
		_, err := tx.NewInsert().Model(&agentRow{ID: a.ID, UserID: a.UserID, ClientID: a.ClientID, Name: a.Name, Host: a.Host,
			Scopes: strings.Join(a.Scopes, " "), CreatedAt: stamp(a.CreatedAt), LastUsedAt: tsp(a.LastUsedAt), ExpiresAt: stamp(a.ExpiresAt)}).Exec(ctx)
		return mapErr(err)
	})
}

func (s *Store) ListAgents(ctx context.Context, userID string) ([]accounts.Agent, error) {
	var rows []agentRow
	err := s.db.NewSelect().Model(&rows).Where("user_id = ? AND expires_at > ?", userID, now()).
		Order("created_at DESC", "id DESC").Scan(ctx)
	out := make([]accounts.Agent, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) DeleteAgent(ctx context.Context, userID, id string) (accounts.Agent, error) {
	var r agentRow
	err := s.db.NewDelete().Model(&r).Where("id = ? AND user_id = ?", id, userID).Returning("*").Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) AddAgentTokens(ctx context.Context, id string, until time.Time, tokens ...accounts.AgentToken) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewUpdate().Model((*agentRow)(nil)).Set("expires_at = ?", stamp(until)).
			Where("id = ? AND expires_at > ?", id, now()).Exec(ctx)); err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*agentTokenRow)(nil)).Where("agent_id = ? AND expires_at <= ?", id, now()).Exec(ctx); err != nil {
			return mapErr(err)
		}
		for _, t := range tokens {
			r := agentTokenRow{TokenHash: t.TokenHash, AgentID: id, Refresh: t.Refresh, ExpiresAt: stamp(t.ExpiresAt), UsedAt: tsp(t.UsedAt)}
			if _, err := tx.NewInsert().Model(&r).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}

func (s *Store) GetAgentToken(ctx context.Context, tokenHash string) (accounts.AgentToken, accounts.Agent, error) {
	var t agentTokenRow
	if err := s.db.NewSelect().Model(&t).Where("token_hash = ? AND expires_at > ?", tokenHash, now()).Scan(ctx); err != nil {
		return accounts.AgentToken{}, accounts.Agent{}, mapErr(err)
	}
	var a agentRow
	if err := s.db.NewSelect().Model(&a).Where("id = ? AND expires_at > ?", t.AgentID, now()).Scan(ctx); err != nil {
		return accounts.AgentToken{}, accounts.Agent{}, mapErr(err)
	}
	return accounts.AgentToken{TokenHash: t.TokenHash, AgentID: t.AgentID, Refresh: t.Refresh, ExpiresAt: t.ExpiresAt, UsedAt: t.UsedAt},
		a.domain(), nil
}

func (s *Store) UseAgentToken(ctx context.Context, tokenHash string, at time.Time) error {
	_, err := s.db.NewUpdate().Model((*agentTokenRow)(nil)).Set("used_at = ?", stamp(at)).
		Where("token_hash = ? AND used_at IS NULL", tokenHash).Exec(ctx)
	return mapErr(err)
}

func (s *Store) TouchAgent(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.NewUpdate().Model((*agentRow)(nil)).Set("last_used_at = ?", stamp(at)).Where("id = ?", id).Exec(ctx)
	return mapErr(err)
}
