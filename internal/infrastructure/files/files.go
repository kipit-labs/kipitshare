// Package files is the volume: the library of files to share and the incoming area uploads grow in, under the data
// directory. Every path goes through an os.Root, so none leaves its folder, by .., absolutely or through a symlink.
package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

const (
	library  = "library"
	incoming = ".incoming"
)

var (
	_ domain.Volume = (*Volume)(nil)
	_ domain.Opener = (*Volume)(nil)
)

type Volume struct {
	dir  string
	data *os.Root // the data directory: the library and the incoming area, by their names
	lib  *os.Root // the library alone: what clients name is resolved here
}

// Open opens the volume at dir, making its library and incoming folders.
func Open(dir string) (*Volume, error) {
	for _, d := range []string{library, incoming} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o750); err != nil {
			return nil, err
		}
	}
	data, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	lib, err := data.OpenRoot(library)
	if err != nil {
		_ = data.Close()
		return nil, err
	}
	return &Volume{dir: dir, data: data, lib: lib}, nil
}

func (v *Volume) Close() error { return errors.Join(v.lib.Close(), v.data.Close()) }

func (v *Volume) List() ([]domain.Entry, error) {
	var out []domain.Entry
	err := fs.WalkDir(v.lib.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			if p == "." {
				return err
			}
			return nil // a folder that can't be read: the rest still lists
		case d.IsDir():
			if p != "." && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		// lib.Stat follows a symlink only inside the library: one pointing out fails, and isn't listed.
		// shortcut: an outward symlink is skipped silently; log it once when someone asks why a file doesn't show.
		if info, serr := v.lib.Stat(p); serr == nil && info.Mode().IsRegular() {
			out = append(out, domain.Entry{Path: p, Size: info.Size(), MTime: info.ModTime().UTC(), Version: version(info)})
		}
		return nil
	})
	return out, err
}

// version is a file's domain.Entry.Version.
func version(info fs.FileInfo) string {
	var inode uint64
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		inode = st.Ino
	}
	return fmt.Sprintf("%x-%x-%x", info.Size(), info.ModTime().UnixNano(), inode)
}

func (v *Volume) Version(p string) (string, error) {
	p, err := local(p)
	if err != nil {
		return "", err
	}
	info, err := v.lib.Stat(p)
	if err != nil {
		return "", err
	}
	return version(info), nil
}

// local is p as a path inside the library, or ErrNotFound.
func local(p string) (string, error) {
	if p == "" || !filepath.IsLocal(filepath.FromSlash(p)) {
		return "", domain.ErrNotFound
	}
	return p, nil
}

func (v *Volume) Remove(p string) error {
	p, err := local(p)
	if err != nil {
		return err
	}
	err = v.lib.Remove(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil && strings.Contains(err.Error(), "escapes from parent"):
		return domain.ErrNotFound
	}
	return err
}

// Open opens a library file to read, as an *os.File: sent from it, a response goes out by sendfile.
// Prune removes dir and the folders under it that are empty, deepest first: one still holding anything stays, and so
// do the folders above it. A symlink is never followed, nor removed.
func (v *Volume) Prune(dir string) error {
	dir, err := local(dir)
	if err != nil {
		return err
	}
	fi, err := v.lib.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil && strings.Contains(err.Error(), "escapes from parent"):
		return domain.ErrNotFound
	case err != nil:
		return err
	case !fi.IsDir():
		return nil
	}
	var dirs []string
	// WalkDir goes in lexical order, a folder before what it holds: backwards, each folder comes after its content
	_ = fs.WalkDir(v.lib.FS(), dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for _, d := range slices.Backward(dirs) {
		err := v.lib.Remove(d)
		if err != nil && !errors.Is(err, syscall.ENOTEMPTY) && !errors.Is(err, syscall.EEXIST) && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (v *Volume) Open(p string) (domain.Content, error) {
	p, err := local(p)
	if err != nil {
		return nil, err
	}
	f, err := v.lib.Open(p)
	switch {
	case errors.Is(err, fs.ErrNotExist), err != nil && strings.Contains(err.Error(), "escapes from parent"):
		return nil, domain.ErrNotFound
	case err != nil:
		return nil, err
	}
	return f, nil
}

// in is the incoming file of id, which our ids never let out of the incoming folder.
func in(id string) (string, error) {
	if id == "" || strings.ContainsAny(id, `/\`) || strings.HasPrefix(id, ".") {
		return "", domain.ErrNotFound
	}
	return path.Join(incoming, id), nil
}

func (v *Volume) Incoming() ([]string, error) {
	list, err := fs.ReadDir(v.data.FS(), incoming)
	ids := make([]string, 0, len(list))
	for _, e := range list {
		ids = append(ids, e.Name())
	}
	return ids, err
}

func (v *Volume) open(id string, flag int) (domain.Chunk, error) {
	p, err := in(id)
	if err != nil {
		return nil, err
	}
	return v.data.OpenFile(p, flag, 0o640)
}

func (v *Volume) CreateIncoming(id string) (domain.Chunk, error) {
	return v.open(id, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
}

func (v *Volume) AppendIncoming(id string) (domain.Chunk, error) {
	return v.open(id, os.O_WRONLY|os.O_APPEND)
}

func (v *Volume) IncomingSize(id string) (int64, error) {
	p, err := in(id)
	if err != nil {
		return 0, err
	}
	info, err := v.data.Stat(p)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func (v *Volume) RemoveIncoming(id string) error {
	p, err := in(id)
	if err != nil {
		return err
	}
	if err := v.data.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (v *Volume) Publish(id, name string) (string, error) {
	src, err := in(id)
	if err != nil {
		return "", err
	}
	if _, err := local(name); err != nil || strings.ContainsAny(name, `/\`) {
		return "", domain.ErrNotFound
	}
	ext := path.Ext(name)
	for n := 1; n <= 10000; n++ {
		cand := name
		if n > 1 {
			cand = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext)
		}
		// A hard link never replaces a file, so a name a drop took at the same moment stays the drop's.
		err := v.data.Link(src, path.Join(library, cand))
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil { // a filesystem without hard links: check, then rename
			if _, serr := v.lib.Lstat(cand); serr == nil {
				continue
			}
			return cand, v.data.Rename(src, path.Join(library, cand))
		}
		return cand, v.data.Remove(src)
	}
	return "", fmt.Errorf("no free name for %q", name)
}

func (v *Volume) Free() (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(v.dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * st.Bsize, nil // Linux's Statfs_t: the image and CI run Linux
}
