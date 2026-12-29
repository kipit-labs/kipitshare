package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// Each file's SHA-256 is computed in the background, one file at a time, and kept with the version of the file it is
// of. The scan finds the files without one of what they are now: new, changed on the volume, or there before checksums
// were. A stop loses the file under way only, which starts again.

const (
	hashChunk = 1 << 20
	// hashPause slows hashing to about 20 MB/s while a file goes in or out: the disk is the transfers'.
	hashPause = 50 * time.Millisecond
)

// Checksum is f's SHA-256 if it is of the file on the volume now, "" otherwise: not computed yet, or f changed since.
func (s *Service) Checksum(f domain.File) string {
	if f.SHA256 == "" {
		return ""
	}
	if v, err := s.vol.Version(f.Path); err != nil || v != f.SHA256Of {
		return ""
	}
	return f.SHA256
}

// toHash gives RunChecksums the files with a version to hash, in place of the last scan's.
func (s *Service) toHash(files []domain.File, versions map[string]string) {
	select {
	case <-s.unsummed:
	default:
	}
	if len(versions) == 0 {
		return
	}
	list := make([]domain.File, 0, len(versions))
	for _, f := range files {
		if v, ok := versions[f.ID]; ok {
			f.SHA256Of = v
			list = append(list, f)
		}
	}
	s.unsummed <- list // never waits: emptied above, and one scan at a time fills it
}

// RunChecksums hashes the files the scans find until ctx ends, slowly while sending says a file goes out or an upload
// comes in.
func (s *Service) RunChecksums(ctx context.Context, sending func() bool) {
	var todo []domain.File
	failed := map[string]string{} // by file, the version that couldn't be read: not again every scan
	for {
		if len(todo) == 0 {
			select {
			case <-ctx.Done():
				return
			case todo = <-s.unsummed:
			}
		}
		select { // the last scan's list, so a new file goes before a long backlog
		case todo = <-s.unsummed:
		default:
		}
		f := todo[0]
		todo = todo[1:]
		if failed[f.ID] == f.SHA256Of {
			continue
		}
		err := s.hash(ctx, f, sending)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil && !domain.IsKind(err, domain.ErrNotFound) && !notExist(err): // gone meanwhile is no failure
			failed[f.ID] = f.SHA256Of
			s.log.Warn("checksum", "file", f.Path, "err", err)
		}
	}
}

// hash computes and keeps the checksum of f, whose SHA256Of is the version to hash. One that changed before or
// meanwhile is left to the next scan.
func (s *Service) hash(ctx context.Context, f domain.File, sending func() bool) error {
	// the scan that listed f may be older than its checksum
	if now, err := s.repo.GetFile(ctx, f.ID); err != nil || now.SHA256Of == f.SHA256Of {
		return err
	}
	if v, err := s.vol.Version(f.Path); err != nil || v != f.SHA256Of {
		return err
	}
	c, err := s.vol.Open(f.Path)
	if err != nil {
		return err
	}
	defer c.Close()
	h, buf := sha256.New(), make([]byte, hashChunk)
	for {
		n, err := c.Read(buf)
		h.Write(buf[:n])
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		pause := time.Duration(0)
		if sending() || s.receiving() {
			pause = hashPause
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
	}
	if v, err := s.vol.Version(f.Path); err != nil || v != f.SHA256Of {
		return err
	}
	return s.repo.SetSHA256(ctx, f.ID, hex.EncodeToString(h.Sum(nil)), f.SHA256Of)
}

// receiving is whether an upload is being written now.
func (s *Service) receiving() bool {
	found := false
	s.writing.Range(func(_, _ any) bool {
		found = true
		return false
	})
	return found
}
