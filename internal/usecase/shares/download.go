package shares

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"math"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/ids"
)

const (
	// idle is how long a download session lives after its last request; life the most it lives after the unlock.
	idle = 6 * time.Hour
	life = 48 * time.Hour
)

// ErrNoSession is a request for the file without a live session for its share.
var ErrNoSession = errors.New("no live download session")

func digest(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func limited(wait time.Duration) error {
	e := *ErrRateLimited
	e.Params = map[string]any{"retry_after": int(math.Ceil(wait.Seconds()))}
	return &e
}

// access is share id as a recipient holding token may see it, with token's live session (nil for none, even with an
// error). ErrNotFound unless the share is active, or ended by its limit while the session is live: those may finish.
func (s *Service) access(ctx context.Context, id, token string) (domain.Share, *domain.DownloadSession, error) {
	sh, err := s.repo.GetShare(ctx, id)
	if err != nil {
		return sh, nil, err
	}
	now := s.clock.Now()
	var ds *domain.DownloadSession
	if token != "" {
		d, err := s.repo.DownloadSession(ctx, id, digest(token), now)
		switch {
		case err == nil:
			ds = &d
		case !domain.IsKind(err, domain.ErrNotFound):
			return sh, nil, err
		}
	}
	switch st := sh.State(now); {
	case st == domain.StateActive, st == domain.StateEnded && sh.EndReason == domain.EndLimit && ds != nil:
		return sh, ds, nil
	}
	return sh, ds, domain.ErrNotFound
}

// Found is whether share id's page has something for the recipient holding token.
func (s *Service) Found(ctx context.Context, id, token string) bool {
	_, _, err := s.access(ctx, id, token)
	return err == nil
}

// Info is what the download page shows.
type Info struct {
	Name          string    `json:"name"`
	Size          int64     `json:"size"`
	DownloadsLeft *int      `json:"downloadsLeft"`
	ExpiresAt     time.Time `json:"expiresAt"`
	Password      bool      `json:"password"`
	Unlocked      bool      `json:"unlocked"`
}

func (s *Service) Info(ctx context.Context, id, token string) (Info, error) {
	sh, ds, err := s.access(ctx, id, token)
	if err != nil {
		return Info{}, err
	}
	return Info{Name: sh.Name(), Size: sh.File.Size, DownloadsLeft: sh.DownloadsLeft(), ExpiresAt: sh.ExpiresAt,
		Password: sh.PasswordHash != "", Unlocked: ds != nil}, nil
}

// Unlock opens a download session on share id for ip with password, and returns its token; token's own session when
// it is live. The IP's limit comes before the share is looked up, so it tells nothing about one.
func (s *Service) Unlock(ctx context.Context, id, password, token, ip string) (string, error) {
	now, network := s.clock.Now(), accounts.NetOf(ip) // an IPv6 client has its /64
	if wait := s.byIP.wait(network, now); wait > 0 {
		return "", limited(wait)
	}
	sh, ds, err := s.access(ctx, id, token)
	switch {
	case domain.IsKind(err, domain.ErrNotFound):
		s.byIP.add(network, now)
		return "", domain.ErrNotFound
	case err != nil:
		return "", err
	case ds != nil:
		return token, nil
	case sh.State(now) != domain.StateActive: // ended by its limit: only the sessions open may finish
		return "", domain.ErrNotFound
	}
	if sh.PasswordHash != "" {
		if wait := s.byShare.wait(id, now); wait > 0 {
			return "", limited(wait)
		}
		ok := false
		if len(password) <= maxPassword {
			if err := s.hashing.do(ctx, func() { ok = s.hasher.Verify(sh.PasswordHash, password) }); err != nil {
				return "", err
			}
		}
		if !ok {
			s.byIP.add(network, now)
			s.byShare.add(id, now)
			if _, err := s.repo.FailPassword(ctx, id, ip, now); err != nil {
				return "", err
			}
			return "", ErrWrongPassword
		}
	}
	token = ids.Secret(32)
	return token, s.repo.AddDownloadSession(ctx, domain.DownloadSession{ID: ids.New(), TokenHash: digest(token), ShareID: id,
		IP: ip, CreatedAt: now, ExpiresAt: now.Add(idle), LastUsedAt: now})
}

// Download is a share's file opened for a session; Close it once sent.
type Download struct {
	Share   domain.Share
	Session domain.DownloadSession
	Content domain.Content
	Stat    fs.FileInfo
	release func()
}

func (d *Download) Close() error {
	d.release()
	return d.Content.Close()
}

// Open opens share id's file for the session holding token: ErrNoSession without a live one, whatever the share,
// ErrNotFound when the share stopped, ErrBusy past the requests a session or the server serves at once.
func (s *Service) Open(ctx context.Context, id, token string) (*Download, error) {
	sh, ds, err := s.access(ctx, id, token)
	switch {
	case ds == nil:
		if err != nil && !domain.IsKind(err, domain.ErrNotFound) {
			return nil, err
		}
		return nil, ErrNoSession
	case err != nil:
		return nil, err
	}
	release, ok := s.serving.take(ds.ID)
	if !ok {
		return nil, ErrBusy
	}
	now := s.clock.Now()
	expires := now.Add(idle)
	if last := ds.CreatedAt.Add(life); expires.After(last) {
		expires = last
	}
	if err := s.repo.TouchDownloadSession(ctx, ds.ID, now, expires); err != nil {
		release()
		return nil, err
	}
	c, err := s.open.Open(sh.File.Path)
	if err != nil {
		release()
		return nil, err
	}
	st, err := c.Stat()
	if err != nil {
		release()
		_ = c.Close()
		return nil, err
	}
	return &Download{Share: sh, Session: *ds, Content: c, Stat: st, release: release}, nil
}

// Count counts session id's download, once: its response reached the file's last byte. Whether this call counted it.
func (s *Service) Count(ctx context.Context, id, ip string) (bool, error) {
	return s.repo.CountDownload(ctx, id, ip, s.clock.Now())
}
