package domain

import (
	"context"
	"io"
	"io/fs"
	"path"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
)

// EndReason is why a share ended.
type EndReason string

const (
	EndLimit       EndReason = "limit"
	EndExpired     EndReason = "expired"
	EndRevoked     EndReason = "revoked"
	EndFileDeleted EndReason = "file_deleted"
)

// ShareState is what a share is now, derived from its fields and its file's, never stored.
type ShareState string

const (
	StateActive  ShareState = "active"
	StateEnded   ShareState = "ended"
	StateMissing ShareState = "missing" // its file is gone from the volume
	StateLocked  ShareState = "locked"  // too many wrong passwords: it refuses everyone
)

// LockAfter is how many wrong passwords lock a share.
const LockAfter = 20

// Share is a link to one library file or several: a password, a number of downloads, an end date. ID is the link.
type Share struct {
	ID              string
	FileID          string // the first of its files
	CreatedBy       string
	DisplayName     string // "" for the file's name
	PasswordHash    string // "" for no password
	Password        string // the password itself, for its creator and the admins; "" for none, and once ended
	MaxDownloads    *int   // nil for unlimited
	Downloads       int
	ExpiresAt       time.Time
	DeleteFileOnEnd bool
	// NotifyOnDownload is whether its creator gets an email at each download counted.
	NotifyOnDownload bool
	EndedAt          *time.Time
	EndReason        EndReason
	FailedAttempts   int
	LockedAt         *time.Time
	CreatedAt        time.Time
	File             File   // the first file it shares, deleted or not
	Files            []File // every file it shares, in order, the first included
	// FileDownloads is how often each of Files was downloaded whole, in the same order.
	FileDownloads []int
	// Visits counts the download sessions opened; BytesSent what its files sent, Sending how long its sessions were
	// sending them (a session's parallel requests count once) and LastSentAt when they last sent.
	Visits     int
	BytesSent  int64
	Sending    time.Duration
	LastSentAt *time.Time
}

// State is the share's state at now: an end date passed ends it, though the sweeper hasn't written it yet.
func (s Share) State(now time.Time) ShareState {
	switch {
	case s.EndedAt != nil || !now.Before(s.ExpiresAt):
		return StateEnded
	case s.missing():
		return StateMissing
	case s.LockedAt != nil:
		return StateLocked
	}
	return StateActive
}

// missing is whether a file of the share is gone from the volume: the share can't be served whole.
func (s Share) missing() bool {
	if s.File.MissingAt != nil {
		return true
	}
	for _, f := range s.Files {
		if f.MissingAt != nil {
			return true
		}
	}
	return false
}

// Size is what the share's files weigh together.
func (s Share) Size() int64 {
	if len(s.Files) == 0 {
		return s.File.Size
	}
	var n int64
	for _, f := range s.Files {
		n += f.Size
	}
	return n
}

// Reason is why the share ended, an end date passed included; "" while it hasn't.
func (s Share) Reason(now time.Time) EndReason {
	if s.EndedAt == nil && !now.Before(s.ExpiresAt) {
		return EndExpired
	}
	return s.EndReason
}

// Name is what the recipient sees: the display name, else the file's name.
func (s Share) Name() string {
	if s.DisplayName != "" {
		return s.DisplayName
	}
	return path.Base(s.File.Path)
}

// DownloadsLeft is how many downloads may still start; nil for unlimited.
func (s Share) DownloadsLeft() *int {
	if s.MaxDownloads == nil {
		return nil
	}
	n := max(*s.MaxDownloads-s.Downloads, 0)
	return &n
}

// DownloadSession is a recipient's unlocked access to one share, held by a cookie whose token's SHA-256 it keeps.
type DownloadSession struct {
	ID         string
	TokenHash  string
	ShareID    string
	IP         string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt time.Time
	CountedAt  *time.Time // when its download was counted, once
}

// EventKind is what an activity event records.
type EventKind string

const (
	EventUpload         EventKind = "upload"
	EventDrop           EventKind = "drop"
	EventMissing        EventKind = "missing"
	EventDelete         EventKind = "delete"
	EventDownload       EventKind = "download"
	EventEnded          EventKind = "ended" // Detail is the reason
	EventWrongPassword  EventKind = "wrong_password"
	EventLocked         EventKind = "locked"
	EventPasswordViewed EventKind = "password_viewed" // Detail is who saw it
	EventEdited         EventKind = "edited"          // Detail is who changed it
)

// Event is one line of the activity log. The store writes it with the change it records.
type Event struct {
	ID      string    `json:"id"`
	Kind    EventKind `json:"kind"`
	ShareID string    `json:"shareId,omitempty"`
	FileID  string    `json:"fileId,omitempty"`
	IP      string    `json:"ip,omitempty"`
	Detail  string    `json:"detail,omitempty"`
	At      time.Time `json:"at"`
	// ShareName and FilePath name the share and the file as they are now, as the activity log lists them: the
	// share's display name or its file's name; "" once gone.
	ShareName string `json:"shareName,omitempty"`
	FilePath  string `json:"filePath,omitempty"`
}

// ShareRepository keeps the shares, their download sessions and the activity log. Each change writes its events.
type ShareRepository interface {
	AddShare(ctx context.Context, s Share) error
	// GetShare is a share with its files.
	GetShare(ctx context.Context, id string) (Share, error)
	// ListShares is every share with its files, newest first.
	ListShares(ctx context.Context) ([]Share, error)
	// EndShare ends a share not ended yet for reason; nothing for one already ended.
	EndShare(ctx context.Context, id string, reason EndReason, at time.Time) error
	// EndExpired ends every share whose end date is before now.
	EndExpired(ctx context.Context, now time.Time) error
	// UpdateShare writes what an edit changes of sh (name, password, limit, end date, "delete file", notices, lock,
	// end) with events, unless its downloads or whether it ended changed since sh was read: domain.ErrConflict then.
	UpdateShare(ctx context.Context, sh Share, was Share, events ...Event) error
	// FailPassword counts a wrong password on share id, from ip, and locks it at LockAfter; whether it is locked now.
	FailPassword(ctx context.Context, id, ip string, at time.Time) (bool, error)
	// FilesToDelete are the files to delete at now: no share of theirs is still on, no session of them is live, and
	// the share that ended last asked for it.
	FilesToDelete(ctx context.Context, now time.Time) ([]File, error)
	// ActiveShares counts the shares active at now, the ended ones a session used after since, and those of serving
	// (sending a file now).
	ActiveShares(ctx context.Context, now, since time.Time, serving []string) (int, error)

	AddDownloadSession(ctx context.Context, d DownloadSession) error
	// DownloadSession is share's live session (expiring after now) holding the token of tokenHash.
	DownloadSession(ctx context.Context, shareID, tokenHash string, now time.Time) (DownloadSession, error)
	TouchDownloadSession(ctx context.Context, id string, used, expires time.Time) error
	// Sent records what a response sent: the bytes, the sending time, and the part of the file the session now holds.
	// Once the session holds all of a file it counts the file's download, and the first time it holds a whole file or
	// the archive, the session's download of the share, once: the share ends in the same step at its limit. Whether
	// this call counted the session's download.
	Sent(ctx context.Context, s Sent) (bool, error)
	// Forget drops the sessions expired before sessions and the events older than events.
	Forget(ctx context.Context, sessions, events time.Time) error

	// AddEvent writes an event no change goes with.
	AddEvent(ctx context.Context, e Event) error
	// ListEvents is the activity log, newest first: limit events older than the event before ("" for the newest).
	ListEvents(ctx context.Context, before string, limit int) ([]Event, error)
}

// Mailer sends a plain-text email.
type Mailer = accounts.Mailer

// PasswordHasher hashes share passwords.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) bool
}

// Content is a library file opened for reading.
type Content interface {
	io.ReadSeekCloser
	Stat() (fs.FileInfo, error)
}

// Opener opens library files for reading; a path leaving the library is ErrNotFound.
type Opener interface {
	Open(path string) (Content, error)
}
