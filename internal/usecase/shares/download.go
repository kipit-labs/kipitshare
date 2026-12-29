package shares

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"path"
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
	Size          int64     `json:"size"`            // all its files together
	Count         int       `json:"count"`           // how many files
	Files         []Entry   `json:"files,omitempty"` // each file, once unlocked, for a share of several
	DownloadsLeft *int      `json:"downloadsLeft"`
	ExpiresAt     time.Time `json:"expiresAt"`
	Password      bool      `json:"password"`
	Unlocked      bool      `json:"unlocked"`
	SHA256        string    `json:"sha256,omitempty"` // the file's, once unlocked and computed, for a share of one
}

func (s *Service) Info(ctx context.Context, id, token string) (Info, error) {
	sh, ds, err := s.access(ctx, id, token)
	if err != nil {
		return Info{}, err
	}
	info := Info{Name: sh.Name(), Size: sh.Size(), Count: len(sh.Files), DownloadsLeft: sh.DownloadsLeft(), ExpiresAt: sh.ExpiresAt,
		Password: sh.PasswordHash != "", Unlocked: ds != nil}
	switch {
	case ds == nil:
	case len(sh.Files) == 1:
		info.SHA256 = s.lib.Checksum(sh.Files[0])
	default:
		for i, name := range Entries(sh.Files) {
			info.Files = append(info.Files, Entry{Name: name, Size: sh.Files[i].Size, SHA256: s.lib.Checksum(sh.Files[i])})
		}
	}
	return info, nil
}

// Entry is one file of a share as its recipient sees it: its path below the folder the share's files are in.
type Entry struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256,omitempty"` // "" until computed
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

// Download is a share's file, or the archive of its files, opened for a session; Close it once sent.
type Download struct {
	Share   domain.Share
	Session domain.DownloadSession
	Name    string // the file's name, or the archive's
	Size    int64
	ModTime time.Time
	Content io.ReadSeekCloser // the library file itself when one: a response sends it by sendfile
	// position is the file in the share, domain.Archive for the archive.
	position int
	clock    domain.Clock
	release  func(time.Time) time.Duration
}

// Close closes the file and frees its slot, once Sent did not.
func (d *Download) Close() error {
	d.release(d.clock.Now())
	return d.Content.Close()
}

// All is what Open gives for a share as a whole: its file, or the archive of its files.
const All = -1

// Open opens share id's file n (0 first), or All, for the session holding token: ErrNoSession without a live one,
// whatever the share, ErrNotFound when the share stopped or has no file n, ErrBusy past the requests a session or the
// server serves at once.
func (s *Service) Open(ctx context.Context, id string, n int, token string) (*Download, error) {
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
	now := s.clock.Now()
	release, ok := s.serving.take(ds.ID, sh.ID, now)
	if !ok {
		return nil, ErrBusy
	}
	expires := now.Add(idle)
	if last := ds.CreatedAt.Add(life); expires.After(last) {
		expires = last
	}
	if err := s.repo.TouchDownloadSession(ctx, ds.ID, now, expires); err != nil {
		release(now)
		return nil, err
	}
	d, err := s.content(sh, n)
	if err != nil {
		release(now)
		return nil, err
	}
	d.Share, d.Session, d.clock, d.release = sh, *ds, s.clock, release
	return d, nil
}

// content opens share's file n, or All.
func (s *Service) content(sh domain.Share, n int) (*Download, error) {
	if n == All && len(sh.Files) > 1 {
		a, err := newArchive(s.open, sh)
		if err != nil {
			return nil, err
		}
		return &Download{Name: top(sh.Name()) + ".tar", Size: a.size, ModTime: a.ModTime(), Content: a, position: domain.Archive}, nil
	}
	if n == All {
		n = 0
	}
	if n < 0 || n >= len(sh.Files) {
		return nil, domain.ErrNotFound
	}
	c, err := s.open.Open(sh.Files[n].Path)
	if err != nil {
		return nil, err
	}
	st, err := c.Stat()
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	return &Download{Name: path.Base(sh.Files[n].Path), Size: st.Size(), ModTime: st.ModTime(), Content: c, position: n}, nil
}

// Sent records what a response sent of d to ip: bytes in all, of which [start, end) of the file (end == start for
// none), and frees its slot. It counts the download once the session holds all of the file: whatever order its parts
// came in, a part sent twice once. Whether it counted the session's download of the share: the notice then goes out in
// the background.
func (s *Service) Sent(ctx context.Context, d *Download, ip string, start, end, bytes int64) (bool, error) {
	now := s.clock.Now()
	counted, err := s.repo.Sent(ctx, domain.Sent{SessionID: d.Session.ID, ShareID: d.Share.ID, IP: ip, At: now, Position: d.position,
		Size: d.Size, Files: len(d.Share.Files), Start: start, End: end, Bytes: bytes, Sending: d.release(now)})
	if counted {
		s.notify(d.Share.ID)
	}
	return counted, err
}
