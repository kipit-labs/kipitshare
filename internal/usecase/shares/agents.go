package shares

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// What a person's AI agent may do with shares. A file's name or a share's may be written to trick it, so it is trusted
// less than its person: it never holds what opens a share (an existing link, any password), and nothing it does deletes
// a file, a share's end included.

// The refusals, as the agent reads them: the app never shows them, so they have no translation (domain.Coded).
var (
	ErrNoSuchShare = &domain.Error{Kind: domain.ErrNotFound, Code: "agent_no_such_share", Msg: "no such share: list_shares has the ids"}
	ErrAgentEnded  = &domain.Error{Kind: domain.ErrConflict, Code: "agent_share_ended",
		Msg: "this share has ended: make a new one, or its person opens it again in kipitshare"}
	ErrAgentOpen = &domain.Error{Kind: domain.ErrForbidden, Code: "agent_no_password",
		Msg: "this share has no password, its link alone opens it: only its person changes it, in kipitshare. end_share can end it"}
	ErrAgentSooner = &domain.Error{Kind: domain.ErrForbidden, Code: "agent_would_delete",
		Msg: "this share deletes its files when it ends, and an agent deletes nothing: it can't end sooner. end_share ends it and keeps the files"}
)

// Ref names share id to an agent: the id itself is the link.
func Ref(id string) string {
	if id == "" {
		return ""
	}
	return digest(id)[:16]
}

// byRef is the share an agent names, not ended.
func (s *Service) byRef(ctx context.Context, ref string) (domain.Share, error) {
	list, err := s.repo.ListShares(ctx)
	if err != nil {
		return domain.Share{}, err
	}
	for _, sh := range list {
		switch {
		case Ref(sh.ID) != ref:
		case sh.State(s.clock.Now()) == domain.StateEnded:
			return sh, ErrAgentEnded
		default:
			return sh, nil
		}
	}
	return domain.Share{}, ErrNoSuchShare
}

// AgentCreate makes the share n for owner's agent: with a password made here, which only the app shows, and keeping its
// files when it ends.
func (s *Service) AgentCreate(ctx context.Context, owner string, n New) (domain.Share, error) {
	keep, p := false, rand.Text() // letters and 2 to 7, none alike
	n.Password, n.DeleteFileOnEnd = p[:4]+"-"+p[4:8]+"-"+p[8:12], &keep
	return s.Create(ctx, owner, n)
}

// AgentEdit changes the name, the limit or the end of the share ref for editor's agent.
func (s *Service) AgentEdit(ctx context.Context, ref, editor string, name *string, limit Maybe[int], end *time.Time) (domain.Share, error) {
	sh, err := s.byRef(ctx, ref)
	switch {
	case err != nil:
		return sh, err
	case sh.PasswordHash == "":
		return sh, ErrAgentOpen
	case sh.DeleteFileOnEnd && (end != nil && end.Before(sh.ExpiresAt) || limit.Set && lower(limit.Value, sh.MaxDownloads)):
		return sh, ErrAgentSooner
	}
	return s.Edit(ctx, sh.ID, editor, Edit{DisplayName: name, MaxDownloads: limit, ExpiresAt: end})
}

// lower is whether limit allows fewer downloads than was; nil is unlimited.
func lower(limit, was *int) bool { return limit != nil && (was == nil || *limit < *was) }

// AgentEnd ends the share ref for editor's agent. Its files stay, whatever the share was to do with them.
func (s *Service) AgentEnd(ctx context.Context, ref, editor string) (domain.Share, error) {
	sh, err := s.byRef(ctx, ref)
	if err != nil {
		return sh, err
	}
	keep := false
	if _, err := s.Edit(ctx, sh.ID, editor, Edit{DeleteFileOnEnd: &keep}); err != nil { // checks who may, and logs them
		return sh, err
	}
	if err := s.Revoke(ctx, sh.ID); err != nil {
		return sh, err
	}
	return s.repo.GetShare(ctx, sh.ID)
}
