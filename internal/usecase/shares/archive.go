package shares

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// A share of several files downloads as one tar built on the fly: each file's header, its bytes, zeros up to a
// 512-byte block, then two zero blocks. The headers depend only on the files' names, sizes and mtimes, kept by the
// share, so the archive has the same bytes on every request: its size is known up front and Range resumes it.

const block = 512

// common is the folder every file of files is in, "" for the library's root.
func common(files []domain.File) string {
	dir := path.Dir(files[0].Path)
	for _, f := range files[1:] {
		for dir != "." && !strings.HasPrefix(f.Path, dir+"/") {
			dir = path.Dir(dir)
		}
	}
	if dir == "." {
		return ""
	}
	return dir
}

// Entries are the names of a share's files as the recipient sees them: their paths below the folder they share.
func Entries(files []domain.File) []string {
	dir, out := common(files), make([]string, len(files))
	for i, f := range files {
		out[i] = strings.TrimPrefix(f.Path, dir+"/")
	}
	return out
}

// top is the folder the archive extracts into: the share's name, never a path.
func top(name string) string {
	name = strings.ReplaceAll(name, "/", "_")
	if name == "" || name == "." || name == ".." {
		return "share"
	}
	return name
}

// header is the tar header of a file named name in the archive.
func header(f domain.File, name string) ([]byte, error) {
	var b bytes.Buffer
	err := tar.NewWriter(&b).WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Size: f.Size, Mode: 0o644,
		ModTime: f.MTime.Truncate(time.Second)}) // whole seconds: no PAX record for the mtime
	return b.Bytes(), err
}

// part is one file of the archive: its header from off, then its bytes from off+hdr.
type part struct {
	off, hdr int64
	file     domain.File
	name     string
}

func (p part) end() int64 { return p.off + p.hdr + (p.file.Size+block-1)/block*block }

// archive reads a share's tar from anywhere: a header is made again when read, a file opened when reached.
type archive struct {
	open  domain.Opener
	parts []part
	size  int64
	pos   int64
	cur   domain.Content // the file of parts[at], open
	at    int
}

func newArchive(open domain.Opener, sh domain.Share) (*archive, error) {
	a := &archive{open: open, at: -1}
	root := top(sh.Name())
	for i, name := range Entries(sh.Files) {
		p := part{off: a.size, file: sh.Files[i], name: root + "/" + name}
		h, err := header(p.file, p.name)
		if err != nil {
			return nil, fmt.Errorf("tar header of %s: %w", p.file.Path, err)
		}
		p.hdr = int64(len(h))
		a.parts = append(a.parts, p)
		a.size = p.end()
	}
	a.size += 2 * block
	return a, nil
}

// ModTime is the newest of the files' mtimes.
func (a *archive) ModTime() time.Time {
	var t time.Time
	for _, p := range a.parts {
		if p.file.MTime.After(t) {
			t = p.file.MTime
		}
	}
	return t
}

func (a *archive) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += a.pos
	case io.SeekEnd:
		offset += a.size
	}
	if offset < 0 {
		return a.pos, errors.New("archive: seek before the start")
	}
	a.pos = offset
	return offset, nil
}

// shortcut: the archive goes out through a 32 KB copy, not sendfile; a WriterTo handing each file's *os.File to the
// response would bring sendfile back if a plain listener's CPU ever matters.
func (a *archive) Read(b []byte) (int, error) {
	if a.pos >= a.size {
		return 0, io.EOF
	}
	i := sort.Search(len(a.parts), func(i int) bool { return a.parts[i].end() > a.pos })
	if i == len(a.parts) { // the two zero blocks at the end
		return a.zeros(b, a.size)
	}
	p := a.parts[i]
	rel := a.pos - p.off
	switch {
	case rel < p.hdr:
		h, err := header(p.file, p.name)
		if err != nil {
			return 0, err
		}
		n := copy(b, h[rel:])
		a.pos += int64(n)
		return n, nil
	case rel < p.hdr+p.file.Size:
		return a.content(b, i, rel-p.hdr)
	}
	return a.zeros(b, p.end())
}

// zeros fills b with zeros up to until.
func (a *archive) zeros(b []byte, until int64) (int, error) {
	n := int(min(int64(len(b)), until-a.pos))
	clear(b[:n])
	a.pos += int64(n)
	return n, nil
}

// content reads part i's file from at.
func (a *archive) content(b []byte, i int, at int64) (int, error) {
	if a.at != i {
		if err := a.Close(); err != nil {
			return 0, err
		}
		c, err := a.open.Open(a.parts[i].file.Path)
		if err != nil {
			return 0, err
		}
		a.cur, a.at = c, i
	}
	if _, err := a.cur.Seek(at, io.SeekStart); err != nil {
		return 0, err
	}
	b = b[:min(int64(len(b)), a.parts[i].file.Size-at)]
	n, err := a.cur.Read(b)
	a.pos += int64(n)
	if errors.Is(err, io.EOF) && n == 0 { // shorter than the share knows it: the archive can't be whole
		err = io.ErrUnexpectedEOF
	} else if errors.Is(err, io.EOF) {
		err = nil // the next read finds it
	}
	return n, err
}

func (a *archive) Close() error {
	if a.cur == nil {
		return nil
	}
	err := a.cur.Close()
	a.cur, a.at = nil, -1
	return err
}
