// Package library keeps the files that can be shared: the ones dropped on the volume, found by a scan, and the ones
// uploaded, which land in the incoming area and move into the library once whole.
package library

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/ids"
)

const (
	// settle is how long a dropped file's size and mtime stay the same before it is listed: a copy under way changes them.
	settle = 10 * time.Second
	// reserve is the room an upload must leave free on the volume.
	reserve = 1 << 30
	// idle is how long an upload may go without a byte before it is dropped.
	idle = 24 * time.Hour
)

var (
	ErrInvalidName = domain.Coded(domain.ErrInvalid, "invalid_name",
		"a file name has no slash nor control character, doesn't start with a dot and takes at most 255 bytes")
	ErrNoSpace = domain.Coded(domain.ErrNoSpace, "insufficient_storage", "not enough room left on the volume")
)

type Service struct {
	repo  domain.FileRepository
	vol   domain.Volume
	clock domain.Clock
	log   *slog.Logger

	mu    sync.Mutex      // one scan at a time
	cands map[string]cand // dropped files not listed yet, by path
	// writing holds the incoming files a request is writing, by id: a sweep leaves them alone. busy holds the uploads a
	// PATCH is writing: one at a time each.
	writing, busy sync.Map
	// unsummed is the last scan's files without a checksum of what they are now, newest first (checksums.go).
	unsummed chan []domain.File
}

// cand is a dropped file as a scan last saw it, and since when it has looked so.
type cand struct {
	size  int64
	mtime time.Time
	since time.Time
}

func NewService(repo domain.FileRepository, vol domain.Volume, clock domain.Clock, log *slog.Logger) *Service {
	return &Service{repo: repo, vol: vol, clock: clock, log: log, cands: map[string]cand{}, unsummed: make(chan []domain.File, 1)}
}

// List is every file not deleted, missing ones flagged, newest first.
func (s *Service) List(ctx context.Context) ([]domain.File, error) {
	files, err := s.repo.ListFiles(ctx)
	for i, f := range files {
		files[i].SHA256 = s.Checksum(f)
	}
	return files, err
}

// Get is a file not deleted.
func (s *Service) Get(ctx context.Context, id string) (domain.File, error) {
	return s.repo.GetFile(ctx, id)
}

// Delete removes a file from the volume, uploaded or dropped, and from the list; its shares end with it.
func (s *Service) Delete(ctx context.Context, id string) error {
	f, err := s.repo.GetFile(ctx, id)
	if err != nil {
		return err
	}
	if err := s.vol.Remove(f.Path); err != nil {
		return err
	}
	return s.repo.DeleteFile(ctx, id, s.clock.Now())
}

// DeleteFolder deletes every listed file under folder, in its subfolders too, as Delete does, then the folders left
// empty. A file not listed yet (a copy still under way) stays, and so does its folder. A folder with no listed file
// is ErrNotFound.
func (s *Service) DeleteFolder(ctx context.Context, folder string) error {
	folder = strings.Trim(folder, "/")
	files, err := s.repo.ListFiles(ctx)
	if err != nil {
		return err
	}
	n := 0
	for _, f := range files {
		if folder == "" || !strings.HasPrefix(f.Path, folder+"/") {
			continue
		}
		if err := s.Delete(ctx, f.ID); err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return s.vol.Prune(folder)
}

// validName is whether name can be an upload's: a base name, not hidden.
func validName(name string) bool {
	return name != "" && len(name) <= 255 && utf8.ValidString(name) && !strings.HasPrefix(name, ".") &&
		!strings.ContainsFunc(name, func(r rune) bool { return r == '/' || r == '\\' || r < 0x20 || r == 0x7f })
}

// listed is whether a dropped path may be listed: nothing hidden on its way, no partial download.
func listed(path string) bool {
	for _, part := range strings.Split(path, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	lower := strings.ToLower(path)
	for _, ext := range []string{".part", ".tmp", ".crdownload"} {
		if strings.HasSuffix(lower, ext) {
			return false
		}
	}
	return true
}

// Scan brings the list in line with the volume: settled drops are added, files gone are marked missing, and come back
// when a file of the same path and size is there again.
func (s *Service) Scan(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := s.vol.List()
	if err != nil {
		return err
	}
	files, err := s.repo.ListFiles(ctx)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	known := make(map[string]domain.File, len(files))
	for _, f := range files {
		known[f.Path] = f
	}
	seen, versions := map[string]bool{}, map[string]string{}
	for _, e := range entries {
		if !listed(e.Path) {
			continue
		}
		seen[e.Path] = true
		if f, ok := known[e.Path]; ok {
			// one written to just now may still be: hashed once it has held still, as a drop is listed
			if age := now.Sub(e.MTime); f.SHA256Of != e.Version && (age < 0 || age >= settle) {
				versions[f.ID] = e.Version
			}
			// shortcut: a listed file rewritten in place keeps its listed size; follow it when someone replaces files so.
			if f.MissingAt != nil && f.Size == e.Size {
				if err := s.repo.SetMissing(ctx, f.ID, nil); err != nil {
					return err
				}
			}
			continue
		}
		c, ok := s.cands[e.Path]
		if !ok || c.size != e.Size || !c.mtime.Equal(e.MTime) {
			s.cands[e.Path] = cand{e.Size, e.MTime, now}
			continue
		}
		if now.Sub(c.since) < settle {
			continue
		}
		delete(s.cands, e.Path)
		err := s.repo.AddFile(ctx, domain.File{ID: ids.New(), Path: e.Path, Size: e.Size, MTime: e.MTime, Origin: domain.OriginDrop, CreatedAt: now})
		if err != nil && !domain.IsKind(err, domain.ErrConflict) { // a conflict: an upload took the path meanwhile
			return err
		}
	}
	s.toHash(files, versions)
	for p := range s.cands {
		if !seen[p] {
			delete(s.cands, p)
		}
	}
	for _, f := range files {
		if f.MissingAt == nil && !seen[f.Path] {
			if err := s.repo.SetMissing(ctx, f.ID, &now); err != nil {
				return err
			}
		}
	}
	return nil
}

// Sweep drops the uploads idle for a day, and the incoming files no upload owns (left by a crash).
func (s *Service) Sweep(ctx context.Context) error {
	// The files first: an upload's row is written before its file, so every file listed has its row in the list after.
	incoming, err := s.vol.Incoming()
	if err != nil {
		return err
	}
	ups, err := s.repo.ListUploads(ctx, "")
	if err != nil {
		return err
	}
	now, owned := s.clock.Now(), map[string]bool{}
	for _, u := range ups {
		_, serr := s.vol.IncomingSize(u.ID)
		if now.Sub(u.UpdatedAt) < idle && serr == nil {
			owned[u.ID] = true
			continue
		}
		if err := s.drop(ctx, u.ID); err != nil {
			return err
		}
	}
	for _, id := range incoming {
		if _, w := s.writing.Load(id); !owned[id] && !w {
			if err := s.vol.RemoveIncoming(id); err != nil {
				return err
			}
		}
	}
	return nil
}

// Run scans every interval and sweeps every minute until ctx ends.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	scan, sweep := time.NewTicker(interval), time.NewTicker(time.Minute)
	defer scan.Stop()
	defer sweep.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case <-scan.C:
			err = s.Scan(ctx)
		case <-sweep.C:
			err = s.Sweep(ctx)
		}
		if err != nil && ctx.Err() == nil {
			s.log.Warn("library", "err", err)
		}
	}
}

func notExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }
