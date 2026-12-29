package domain

import (
	"context"
	"io"
	"time"
)

// Origin is how a file came into the library.
type Origin string

const (
	OriginUpload Origin = "upload"
	OriginDrop   Origin = "drop"
)

// File is one regular file under the library, uploaded or dropped. Path is relative to the library, with "/".
type File struct {
	ID        string     `json:"id"`
	Path      string     `json:"path"`
	Size      int64      `json:"size"`
	MTime     time.Time  `json:"mtime"`
	Origin    Origin     `json:"origin"`
	CreatedAt time.Time  `json:"createdAt"`
	MissingAt *time.Time `json:"missingAt,omitempty"` // gone from the volume since; nil while it is there
	DeletedAt *time.Time `json:"-"`                   // deleted from the library: only an ended share still names it
	Shares    int        `json:"shares"`              // its shares not ended, in ListFiles only
	Downloads int        `json:"downloads"`           // its whole downloads through any share, in ListFiles only
	SHA256    string     `json:"sha256,omitempty"`    // in hex; "" until computed
	SHA256Of  string     `json:"-"`                   // the Version of the file SHA256 is of
}

// Upload is a resumable (tus) upload under way: its bytes are in the volume's incoming area under its ID. Offset is
// how much of it is there, read from the volume, never stored.
type Upload struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"-"`
	Name      string    `json:"name"`
	Length    int64     `json:"length"`
	Offset    int64     `json:"offset"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// FileRepository keeps the library's files and the uploads under way.
type FileRepository interface {
	// ListFiles is every file not deleted, missing ones included, newest first.
	ListFiles(ctx context.Context) ([]File, error)
	GetFile(ctx context.Context, id string) (File, error)
	// AddFile adds f; ErrConflict when a file not deleted has its path.
	AddFile(ctx context.Context, f File) error
	// SetMissing marks a file gone from the volume at at, or back (nil).
	SetMissing(ctx context.Context, id string, at *time.Time) error
	// DeleteFile marks a file deleted: it leaves the list, its row stays for what pointed at it.
	DeleteFile(ctx context.Context, id string, at time.Time) error
	// SetSHA256 keeps a file's checksum, made from the version of.
	SetSHA256(ctx context.Context, id, sum, of string) error

	AddUpload(ctx context.Context, u Upload) error
	GetUpload(ctx context.Context, id string) (Upload, error)
	// ListUploads are the uploads under way: ownerID's, or everyone's for "".
	ListUploads(ctx context.Context, ownerID string) ([]Upload, error)
	TouchUpload(ctx context.Context, id string, at time.Time) error
	DeleteUpload(ctx context.Context, id string) error
}

// Entry is a regular file the volume's library holds.
type Entry struct {
	Path  string
	Size  int64
	MTime time.Time
	// Version changes when the file does: its size, mtime and inode. Not its ctime, which a pod's fsGroup touches on
	// every file at each start.
	Version string
}

// Chunk is an incoming file opened for writing at its end.
type Chunk interface {
	io.Writer
	Sync() error
	Close() error
}

// Volume is the disk: the library and the incoming area beside it. Every library path is relative and stays inside
// the library: one that leaves it (.., absolute, a symlink pointing out) is ErrNotFound.
type Volume interface {
	Opener
	// Version is the Entry.Version of the file at path now.
	Version(path string) (string, error)
	// List walks the library: its regular files, symlinks to files inside it included, hidden folders skipped.
	List() ([]Entry, error)
	Remove(path string) error
	// Prune removes the folder dir and the folders under it that are empty; a folder still holding anything stays.
	Prune(dir string) error

	// Incoming lists the IDs of the incoming files.
	Incoming() ([]string, error)
	// CreateIncoming makes an empty incoming file; AppendIncoming opens one to write at its end.
	CreateIncoming(id string) (Chunk, error)
	AppendIncoming(id string) (Chunk, error)
	IncomingSize(id string) (int64, error)
	RemoveIncoming(id string) error
	// Publish moves an incoming file into the library's root as name, or "name (2).ext" and on when it is taken,
	// never over a file; the path it took.
	Publish(id, name string) (string, error)
	// Free is the room left on the volume, in bytes.
	Free() (int64, error)
}
