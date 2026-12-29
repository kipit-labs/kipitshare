package shares

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

var (
	ErrShareOver = domain.Coded(domain.ErrConflict, "share_over", "a revoked share, or one whose files were deleted, "+
		"can't be changed: make a new one")
	ErrShareChanged = domain.Coded(domain.ErrConflict, "share_changed", "a download was counted while you changed the share: try again")
)

// Maybe is a JSON field that may be left out (Set false), null (Value nil) or a value.
type Maybe[T any] struct {
	Set   bool
	Value *T
}

func (m *Maybe[T]) UnmarshalJSON(b []byte) error {
	m.Set = true
	if bytes.Equal(b, []byte("null")) {
		m.Value = nil
		return nil
	}
	m.Value = new(T)
	return json.Unmarshal(b, m.Value)
}

// Edit is what a change to a share asks for: a field left out keeps its value.
type Edit struct {
	DisplayName     *string    `json:"displayName"` // "" for the file's (or the folder's) name
	Password        *string    `json:"password"`    // "" for none
	MaxDownloads    Maybe[int] `json:"maxDownloads"`
	ExpiresAt       *time.Time `json:"expiresAt"`
	ExpiresIn       *int64     `json:"expiresIn"` // seconds from now; one of ExpiresAt and ExpiresIn
	DeleteFileOnEnd *bool      `json:"deleteFileOnEnd"`
	// NotifyOnDownload is turned on by the creator only: an admin has no say in what someone else is emailed.
	NotifyOnDownload *bool `json:"notifyOnDownload"`
}

// Edit changes share id for editor, its creator or an admin. A new password unlocks a locked share. A limit at or
// under its downloads ends it; a share that ended at its limit or its end date opens again once both allow it. A
// revoked share, or one whose files were deleted, stays as it is (ErrShareOver).
func (s *Service) Edit(ctx context.Context, id, editor string, e Edit) (domain.Share, error) {
	was, err := s.repo.GetShare(ctx, id)
	if err != nil {
		return was, err
	}
	u, err := s.users.GetUser(ctx, editor)
	if err != nil {
		return was, err
	}
	now := s.clock.Now()
	switch r := was.Reason(now); {
	case was.CreatedBy != u.ID && !u.IsAdmin():
		return was, ErrNotYourShare
	case r == domain.EndRevoked, r == domain.EndFileDeleted, deleted(was):
		return was, ErrShareOver
	case e.NotifyOnDownload != nil && *e.NotifyOnDownload && !s.mayNotify(u.ID, was.CreatedBy):
		return was, invalid("notifyOnDownload")
	}
	sh, err := s.apply(ctx, was, e, now)
	if err != nil {
		return was, err
	}
	events := []domain.Event{{Kind: domain.EventEdited, ShareID: sh.ID, FileID: sh.FileID, Detail: u.Name, At: now}}
	full := sh.MaxDownloads != nil && sh.Downloads >= *sh.MaxDownloads
	switch {
	case sh.EndedAt == nil && full:
		sh.EndedAt, sh.EndReason, sh.Password = &now, domain.EndLimit, ""
		events = append(events, domain.Event{Kind: domain.EventEnded, ShareID: sh.ID, FileID: sh.FileID, Detail: string(domain.EndLimit), At: now})
	case sh.EndedAt != nil && !full && now.Before(sh.ExpiresAt):
		sh.EndedAt, sh.EndReason = nil, ""
	}
	if err := s.repo.UpdateShare(ctx, sh, was, events...); err != nil {
		if domain.IsKind(err, domain.ErrConflict) {
			return was, ErrShareChanged
		}
		return was, err
	}
	return s.repo.GetShare(ctx, id)
}

// apply is sh with e's changes, checked as a new share's are.
func (s *Service) apply(ctx context.Context, sh domain.Share, e Edit, now time.Time) (domain.Share, error) {
	if e.DisplayName != nil {
		if !validName(*e.DisplayName) {
			return sh, invalid("displayName")
		}
		sh.DisplayName = strings.TrimSpace(*e.DisplayName)
		if sh.DisplayName == "" && len(sh.Files) > 1 {
			sh.DisplayName = defaultName("", sh.Files)
		}
	}
	if e.MaxDownloads.Set {
		if v := e.MaxDownloads.Value; v != nil && *v < 1 {
			return sh, invalid("maxDownloads")
		}
		sh.MaxDownloads = e.MaxDownloads.Value
	}
	if e.ExpiresAt != nil || e.ExpiresIn != nil {
		end, err := ends(e.ExpiresAt, e.ExpiresIn, now)
		if err != nil {
			return sh, err
		}
		sh.ExpiresAt = end
	}
	if e.DeleteFileOnEnd != nil {
		sh.DeleteFileOnEnd = *e.DeleteFileOnEnd
	}
	if e.NotifyOnDownload != nil {
		sh.NotifyOnDownload = *e.NotifyOnDownload
	}
	if e.Password != nil {
		p := *e.Password
		if len(p) > maxPassword {
			return sh, invalid("password")
		}
		sh.Password, sh.PasswordHash, sh.FailedAttempts, sh.LockedAt = p, "", 0, nil
		if p != "" {
			var err error
			if herr := s.hashing.do(ctx, func() { sh.PasswordHash, err = s.hasher.Hash(p) }); herr != nil {
				return sh, herr
			}
			if err != nil {
				return sh, err
			}
		}
	}
	return sh, nil
}

// deleted is whether a file of the share was deleted from the library: it can't be served again.
func deleted(sh domain.Share) bool {
	for _, f := range append([]domain.File{sh.File}, sh.Files...) {
		if f.DeletedAt != nil {
			return true
		}
	}
	return false
}
