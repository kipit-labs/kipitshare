// Package shares makes links to library files and serves them to recipients: passwords, download sessions, counting,
// the limits that keep guessing and crowds out, and the sweeper that ends shares and deletes their files.
package shares

import (
	"context"
	"errors"
	"log/slog"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/ids"
	"github.com/kipit-labs/kipitshare/internal/usecase/library"
)

const (
	// maxLife is the furthest a share may end.
	maxLife = 365 * 24 * time.Hour
	// maxPassword is the longest password, in bytes.
	maxPassword = 256
	// keepEvents is how long the activity log keeps an event.
	keepEvents = 90 * 24 * time.Hour
	// maxFiles is the most files a share holds: every request of a recipient loads them all.
	maxFiles = 10000
)

var (
	ErrInvalidShare = domain.Coded(domain.ErrInvalid, "invalid_share", "a share needs one to 10000 files of the library "+
		"(a file, files or a folder), an end within a year, at least one download, a password of at most 256 bytes and a display name of at most 255; "+
		"only its creator turns its download notices on, on a server that sends email")
	ErrWrongPassword   = domain.Coded(domain.ErrUnauthorized, "wrong_password", "wrong password")
	ErrRateLimited     = domain.Coded(domain.ErrLimited, "rate_limited", "too many wrong passwords: try again in a minute")
	ErrBusy            = domain.Coded(domain.ErrUnavailable, "busy", "too many requests at once: try again shortly")
	ErrNotYourShare    = domain.Coded(domain.ErrForbidden, "not_your_share", "only the share's creator and the admins see its password or change it")
	ErrPasswordNotKept = domain.Coded(domain.ErrConflict, "password_not_kept", "the password of an ended share, or of one made "+
		"before kipitshare kept them, is gone")
)

// invalid is ErrInvalidShare naming field.
func invalid(field string) error {
	e := *ErrInvalidShare
	e.Params = map[string]any{"field": field}
	return &e
}

type Service struct {
	repo   domain.ShareRepository
	users  domain.UserRepository
	lib    *library.Service
	open   domain.Opener
	hasher domain.PasswordHasher
	clock  domain.Clock
	log    *slog.Logger

	hashing       *gate
	byIP, byShare *limiter
	serving       *slots
	publicURL     string

	// The notices of finished downloads (notice.go): mailer is nil on a server without mail.
	mailer      domain.Mailer
	appURL      string
	mailing     *gate
	noticed     *limiter // notices by share
	capLogged   *limiter // the log line of a share past its cap
	noticing    sync.WaitGroup
	noticeCtx   context.Context
	stopNotices context.CancelFunc
}

// NewService makes the service; publicURL is where the links are, appURL the admin app, mailer nil for no email.
func NewService(repo domain.ShareRepository, users domain.UserRepository, lib *library.Service, open domain.Opener, hasher domain.PasswordHasher,
	clock domain.Clock, log *slog.Logger, publicURL, appURL string, mailer domain.Mailer) *Service {
	ctx, stop := context.WithCancel(context.Background())
	return &Service{repo: repo, users: users, lib: lib, open: open, hasher: hasher, clock: clock, log: log, publicURL: publicURL,
		hashing: newGate(8), byIP: newLimiter(5, time.Minute), byShare: newLimiter(5, time.Minute), serving: newSlots(16, 128),
		mailer: mailer, appURL: appURL, mailing: newGate(noticeQueue), noticed: newLimiter(noticeCap, noticeDay),
		capLogged: newLimiter(1, noticeDay), noticeCtx: ctx, stopNotices: stop}
}

// URL is share id's link.
func (s *Service) URL(id string) string { return s.publicURL + "/d/" + id }

// New is what a new share asks for: one of FileID, FileIDs and Folder.
type New struct {
	FileID          string     `json:"fileId"`
	FileIDs         []string   `json:"fileIds"`      // several files, in the order the recipient sees them
	Folder          string     `json:"folder"`       // every file under this folder of the library now, by path
	Password        string     `json:"password"`     // "" for none
	MaxDownloads    *int       `json:"maxDownloads"` // nil for unlimited
	ExpiresAt       *time.Time `json:"expiresAt"`
	ExpiresIn       *int64     `json:"expiresIn"`       // seconds; one of ExpiresAt and ExpiresIn
	DeleteFileOnEnd *bool      `json:"deleteFileOnEnd"` // nil for the default: an upload's yes, a drop's no
	DisplayName     string     `json:"displayName"`
	// NotifyOnDownload emails the creator at each finished download.
	NotifyOnDownload bool `json:"notifyOnDownload"`
}

// Create makes a share of a library file by owner.
func (s *Service) Create(ctx context.Context, owner string, n New) (domain.Share, error) {
	now := s.clock.Now()
	end, err := ends(n.ExpiresAt, n.ExpiresIn, now)
	switch {
	case err != nil:
		return domain.Share{}, err
	case n.MaxDownloads != nil && *n.MaxDownloads < 1:
		return domain.Share{}, invalid("maxDownloads")
	case len(n.Password) > maxPassword:
		return domain.Share{}, invalid("password")
	case !validName(n.DisplayName):
		return domain.Share{}, invalid("displayName")
	case n.NotifyOnDownload && !s.mayNotify(owner, owner):
		return domain.Share{}, invalid("notifyOnDownload")
	}
	files, err := s.files(ctx, n)
	if err != nil {
		return domain.Share{}, err
	}
	f := files[0]
	sh := domain.Share{ID: ids.Secret(16), FileID: f.ID, CreatedBy: owner, DisplayName: strings.TrimSpace(n.DisplayName), Password: n.Password,
		MaxDownloads: n.MaxDownloads, ExpiresAt: end, DeleteFileOnEnd: f.Origin == domain.OriginUpload,
		NotifyOnDownload: n.NotifyOnDownload, CreatedAt: now, File: f, Files: files}
	if sh.DisplayName == "" && len(files) > 1 {
		sh.DisplayName = defaultName(n.Folder, files)
	}
	if n.DeleteFileOnEnd != nil {
		sh.DeleteFileOnEnd = *n.DeleteFileOnEnd
	}
	if n.Password != "" {
		if err := s.hashing.do(ctx, func() { sh.PasswordHash, err = s.hasher.Hash(n.Password) }); err != nil {
			return domain.Share{}, err
		}
		if err != nil {
			return domain.Share{}, err
		}
	}
	return sh, s.repo.AddShare(ctx, sh)
}

// files are the files n asks for, there on the volume: the field that names them is invalid otherwise.
func (s *Service) files(ctx context.Context, n New) ([]domain.File, error) {
	switch {
	case n.FileID != "" && n.FileIDs == nil && n.Folder == "":
		n.FileIDs = []string{n.FileID}
	case n.FileID == "" && len(n.FileIDs) > 0 && n.Folder == "":
	case n.FileID == "" && n.FileIDs == nil && n.Folder != "":
		return s.folder(ctx, n.Folder)
	default:
		return nil, invalid("fileId")
	}
	field := "fileIds"
	if n.FileID != "" {
		field = "fileId"
	}
	if len(n.FileIDs) > maxFiles {
		return nil, invalid(field)
	}
	files, seen := make([]domain.File, len(n.FileIDs)), make(map[string]bool, len(n.FileIDs))
	for i, id := range n.FileIDs {
		f, err := s.lib.Get(ctx, id)
		switch {
		case domain.IsKind(err, domain.ErrNotFound) || err == nil && (f.MissingAt != nil || seen[id]):
			return nil, invalid(field)
		case err != nil:
			return nil, err
		}
		files[i], seen[id] = f, true
	}
	return files, nil
}

// folder is every file of the library under dir now, missing ones left out, by path.
func (s *Service) folder(ctx context.Context, dir string) ([]domain.File, error) {
	dir = strings.Trim(dir, "/")
	list, err := s.lib.List(ctx)
	if err != nil {
		return nil, err
	}
	var files []domain.File
	for _, f := range list {
		if strings.HasPrefix(f.Path, dir+"/") && f.MissingAt == nil {
			files = append(files, f)
		}
	}
	if len(files) == 0 || len(files) > maxFiles {
		return nil, invalid("folder")
	}
	slices.SortFunc(files, func(a, b domain.File) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}

// defaultName names a share of several files: its folder, else the folder they share, else the first file's name.
func defaultName(folder string, files []domain.File) string {
	if folder != "" {
		return path.Base(strings.Trim(folder, "/"))
	}
	if dir := common(files); dir != "" {
		return path.Base(dir)
	}
	name := path.Base(files[0].Path)
	return strings.TrimSuffix(name, path.Ext(name))
}

// Password is share id's password, for its creator or an admin (viewer): "" for a share without one. The activity
// log keeps who saw it.
func (s *Service) Password(ctx context.Context, id, viewer string) (string, error) {
	sh, err := s.repo.GetShare(ctx, id)
	if err != nil {
		return "", err
	}
	u, err := s.users.GetUser(ctx, viewer)
	if err != nil {
		return "", err
	}
	now := s.clock.Now()
	switch {
	case sh.CreatedBy != u.ID && !u.IsAdmin():
		return "", ErrNotYourShare
	case sh.PasswordHash == "":
		return "", nil
	case sh.Password == "" || sh.State(now) == domain.StateEnded:
		return "", ErrPasswordNotKept
	}
	return sh.Password, s.repo.AddEvent(ctx, domain.Event{Kind: domain.EventPasswordViewed, ShareID: sh.ID, FileID: sh.FileID,
		Detail: u.Name, At: now})
}

// validName is whether name may be a share's display name.
func validName(name string) bool {
	return len(name) <= 255 && utf8.ValidString(name) && !strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// ends is when a share ends: one of its end date at and its life in seconds, after now and within a year.
func ends(at *time.Time, in *int64, now time.Time) (time.Time, error) {
	var end time.Time
	switch {
	case (at == nil) == (in == nil):
		return end, invalid("expiresAt")
	case at != nil:
		end = at.UTC()
	case *in > 0 && *in <= int64(maxLife/time.Second):
		end = now.Add(time.Duration(*in) * time.Second)
	default:
		return end, invalid("expiresIn")
	}
	if !end.After(now) || end.After(now.Add(maxLife)) {
		return end, invalid("expiresAt")
	}
	return end.Truncate(time.Microsecond), nil
}

// Filter picks shares by state: active ones (not ended: active, locked or missing their file), ended ones, or all.
type Filter string

const (
	FilterActive Filter = "active"
	FilterEnded  Filter = "ended"
	FilterAll    Filter = "all"
)

// List is the shares of filter, newest first.
func (s *Service) List(ctx context.Context, filter Filter) ([]domain.Share, error) {
	list, err := s.repo.ListShares(ctx)
	if err != nil || filter == FilterAll {
		return list, err
	}
	now, out := s.clock.Now(), []domain.Share{}
	for _, sh := range list {
		if (sh.State(now) == domain.StateEnded) == (filter == FilterEnded) {
			out = append(out, sh)
		}
	}
	return out, nil
}

// Now is the time the shares' states are read at.
func (s *Service) Now() time.Time { return s.clock.Now() }

// Revoke ends a share: its sessions stop at their next request.
func (s *Service) Revoke(ctx context.Context, id string) error {
	return s.repo.EndShare(ctx, id, domain.EndRevoked, s.clock.Now())
}

// Sweep ends the shares past their end date, deletes the files they leave to delete, and forgets the expired
// sessions and the old events.
func (s *Service) Sweep(ctx context.Context) error {
	now := s.clock.Now()
	if err := s.repo.EndExpired(ctx, now); err != nil {
		return err
	}
	files, err := s.repo.FilesToDelete(ctx, now)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := s.lib.Delete(ctx, f.ID); err != nil && !domain.IsKind(err, domain.ErrNotFound) {
			return err
		}
	}
	return s.repo.Forget(ctx, now, now.Add(-keepEvents))
}

// Run sweeps every interval until ctx ends.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Sweep(ctx); err != nil && !errors.Is(err, context.Canceled) {
				s.log.Warn("shares sweep", "err", err)
			}
		}
	}
}
