package shares

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// memFiles opens library files from memory.
type memFiles map[string]string

type memContent struct{ *bytes.Reader }

func (memContent) Close() error               { return nil }
func (memContent) Stat() (fs.FileInfo, error) { return nil, errors.New("not used") }

func (m memFiles) Open(p string) (domain.Content, error) {
	body, ok := m[p]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return memContent{bytes.NewReader([]byte(body))}, nil
}

func memShare(name string, files memFiles, paths ...string) domain.Share {
	sh := domain.Share{DisplayName: name}
	for _, p := range paths {
		sh.Files = append(sh.Files, domain.File{Path: p, Size: int64(len(files[p])), MTime: time.Date(2026, 12, 5, 9, 0, 0, 123, time.UTC)})
	}
	return sh
}

func TestEntries(t *testing.T) {
	for _, c := range []struct {
		paths []string
		want  string
	}{
		{[]string{"Movies/S1/a.mkv", "Movies/S2/b.mkv"}, "S1/a.mkv S2/b.mkv"},
		{[]string{"Movies/S1/a.mkv", "Movies/S1/b.mkv"}, "a.mkv b.mkv"},
		{[]string{"a.mkv", "Movies/b.mkv"}, "a.mkv Movies/b.mkv"},
		{[]string{"Mo/a", "Movies/b"}, "Mo/a Movies/b"}, // a common prefix isn't a common folder
	} {
		var files []domain.File
		for _, p := range c.paths {
			files = append(files, domain.File{Path: p})
		}
		if got := strings.Join(Entries(files), " "); got != c.want {
			t.Errorf("%v: %q, want %q", c.paths, got, c.want)
		}
	}
	for name, want := range map[string]string{"Trip": "Trip", "a/b": "a_b", "..": "share", "": "share"} {
		if got := top(name); got != want {
			t.Errorf("top(%q) = %q, want %q", name, got, want)
		}
	}
}

// The archive is a tar any reader takes, in a folder named after the share, and read from any offset it gives the same
// bytes: Range resumes it.
func TestArchive(t *testing.T) {
	files := memFiles{"Trip/day1/a.txt": "hello", "Trip/b.bin": strings.Repeat("x", 1000), "Trip/empty": "",
		"Trip/" + strings.Repeat("long", 40): "long name"}
	sh := memShare("Our trip", files, "Trip/day1/a.txt", "Trip/b.bin", "Trip/empty", "Trip/"+strings.Repeat("long", 40))
	a, err := newArchive(files, sh)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := io.ReadAll(a)
	if err != nil || int64(len(whole)) != a.size || a.size%block != 0 {
		t.Fatalf("read %d of %d bytes: %v", len(whole), a.size, err)
	}
	tr, i := tar.NewReader(bytes.NewReader(whole)), 0
	for ; ; i++ {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(tr)
		want := sh.Files[i]
		if h.Name != "Our trip/"+strings.TrimPrefix(want.Path, "Trip/") || string(body) != files[want.Path] || !h.ModTime.Equal(want.MTime.Truncate(time.Second)) {
			t.Errorf("entry %d: %q %q", i, h.Name, body)
		}
	}
	if i != len(sh.Files) {
		t.Errorf("%d entries, want %d", i, len(sh.Files))
	}

	for _, at := range []int64{0, 1, 511, 512, 515, 600, 1536, a.size - 1024, a.size - 1, a.size} {
		if _, err := a.Seek(at, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		rest, err := io.ReadAll(a)
		if err != nil || !bytes.Equal(rest, whole[at:]) {
			t.Errorf("from %d: %d bytes, %v", at, len(rest), err)
		}
	}
	if n, _ := a.Seek(0, io.SeekEnd); n != a.size {
		t.Errorf("size by seeking: %d", n)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
}

// A file shorter on the volume than the share knows it breaks the archive with an error, never with wrong bytes.
func TestArchiveShortFile(t *testing.T) {
	files := memFiles{"a": "abc", "b": "def"}
	sh := memShare("x", files, "a", "b")
	sh.Files[0].Size = 10
	a, err := newArchive(files, sh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(a); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("short file: %v", err)
	}
}

// A file past 8 GiB needs a PAX header: made again, it has the same bytes.
func TestHeaderOfBigFile(t *testing.T) {
	f := domain.File{Size: 200 << 30, MTime: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)}
	h1, err := header(f, "share/movie.mkv")
	h2, _ := header(f, "share/movie.mkv")
	if err != nil || len(h1) <= block || !bytes.Equal(h1, h2) {
		t.Fatalf("header: %d bytes, %v", len(h1), err)
	}
	h, err := tar.NewReader(io.MultiReader(bytes.NewReader(h1), strings.NewReader(""))).Next()
	if err != nil || h.Size != f.Size {
		t.Fatalf("parsed: %+v %v", h, err)
	}
}

// Seeking is relative to where the archive stands or to its end, never before its start; a file gone from the volume
// is an error when reached.
func TestArchiveSeekAndGone(t *testing.T) {
	files := memFiles{"a": "abc"}
	sh := memShare("x", files, "a", "b")
	sh.Files[1].Size = 3
	a, err := newArchive(files, sh)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := a.Seek(-10, io.SeekEnd); n != a.size-10 {
		t.Errorf("from the end: %d", n)
	}
	if n, _ := a.Seek(-5, io.SeekCurrent); n != a.size-15 {
		t.Errorf("from here: %d", n)
	}
	if _, err := a.Seek(-1, io.SeekStart); err == nil {
		t.Error("seeked before the start")
	}
	if _, err := a.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(a); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("a file gone: %v", err)
	}
}
