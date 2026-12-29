package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

func open(t *testing.T) (*Volume, string) {
	t.Helper()
	dir := t.TempDir()
	v, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = v.Close() })
	return v, dir
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func paths(t *testing.T, v *Volume) []string {
	t.Helper()
	list, err := v.List()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range list {
		out = append(out, e.Path)
	}
	slices.Sort(out)
	return out
}

// The library lists its files with their paths, inside symlinks too; a symlink pointing out of it and hidden folders
// never show.
func TestListStaysInTheLibrary(t *testing.T) {
	v, dir := open(t)
	lib := filepath.Join(dir, "library")
	write(t, filepath.Join(lib, "a.mp4"), "aa")
	write(t, filepath.Join(lib, "films", "b.mkv"), "bbb")
	write(t, filepath.Join(lib, ".trash", "c.mp4"), "c")
	write(t, filepath.Join(dir, "kipitshare.db"), "secret")
	if err := os.Symlink(filepath.Join(dir, "kipitshare.db"), filepath.Join(lib, "out.db")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", filepath.Join(lib, "etc")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.mp4", filepath.Join(lib, "in.mp4")); err != nil {
		t.Fatal(err)
	}
	if got, want := paths(t, v), []string{"a.mp4", "films/b.mkv", "in.mp4"}; !slices.Equal(got, want) {
		t.Fatalf("List = %v, want %v", got, want)
	}
	list, _ := v.List()
	for _, e := range list {
		if e.Path == "films/b.mkv" && (e.Size != 3 || e.MTime.IsZero()) {
			t.Errorf("entry %+v", e)
		}
	}
}

// A path leaving the library, by .., absolutely or through a symlink, is refused and touches nothing.
func TestRemoveRefusesPathsOut(t *testing.T) {
	v, dir := open(t)
	write(t, filepath.Join(dir, "kipitshare.db"), "secret")
	write(t, filepath.Join(dir, "other", "x"), "x")
	if err := os.Symlink(filepath.Join(dir, "other"), filepath.Join(dir, "library", "link")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../kipitshare.db", "/etc/hosts", filepath.Join(dir, "kipitshare.db"), "link/x", "a/../../kipitshare.db", ""} {
		if err := v.Remove(p); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("Remove(%q) = %v, want ErrNotFound", p, err)
		}
	}
	for _, p := range []string{"kipitshare.db", "other/x"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Errorf("%s went: %v", p, err)
		}
	}
	write(t, filepath.Join(dir, "library", "films", "a.mp4"), "a")
	if err := v.Remove("films/a.mp4"); err != nil {
		t.Fatal(err)
	}
	if err := v.Remove("films/a.mp4"); err != nil {
		t.Errorf("removing a file already gone: %v", err)
	}
}

// Pruning a folder removes the folders under it left empty, deepest first, and itself once empty; a folder still
// holding a file stays, and so do the folders above it. Nothing outside the library is touched, through .. or a symlink.
func TestPrune(t *testing.T) {
	v, dir := open(t)
	lib := filepath.Join(dir, "library")
	for _, d := range []string{"films/old/1998", "films/empty", "photos/2026"} {
		if err := os.MkdirAll(filepath.Join(lib, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(lib, "films", "copying", "e.mkv.part"), "e")
	write(t, filepath.Join(dir, "other", "empty", ".keep"), "")
	if err := os.Remove(filepath.Join(dir, "other", "empty", ".keep")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "other"), filepath.Join(lib, "link")); err != nil {
		t.Fatal(err)
	}
	if err := v.Prune("films"); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{"films/old": false, "films/empty": false, "films/copying/e.mkv.part": true, "photos/2026": true} {
		if _, err := os.Stat(filepath.Join(lib, p)); (err == nil) != want {
			t.Errorf("%s there: %v, want %v", p, err == nil, want)
		}
	}
	if err := v.Prune("photos"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(lib, "photos")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an empty tree stays: %v", err)
	}
	if err := v.Prune("photos"); err != nil {
		t.Errorf("pruning a folder already gone: %v", err)
	}
	for _, p := range []string{"..", "../other", "/tmp", "", "link/empty"} {
		if err := v.Prune(p); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("Prune(%q) = %v, want ErrNotFound", p, err)
		}
	}
	if err := v.Prune("link"); err != nil {
		t.Errorf("Prune of a symlink: %v", err)
	}
	for _, p := range []string{"other/empty", "library/link"} {
		if _, err := os.Lstat(filepath.Join(dir, p)); err != nil {
			t.Errorf("%s went: %v", p, err)
		}
	}
}

// An incoming file grows by appends and moves into the library under a free name, never over a file.
func TestIncomingAndPublish(t *testing.T) {
	v, dir := open(t)
	write(t, filepath.Join(dir, "library", "a.mp4"), "old")
	write(t, filepath.Join(dir, "library", "a (2).mp4"), "old")
	c, err := v.CreateIncoming("01UP")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Write([]byte("new"))
	_ = c.Close()
	if _, err := v.CreateIncoming("01UP"); err == nil {
		t.Error("CreateIncoming twice: no error")
	}
	c, err = v.AppendIncoming("01UP")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Write([]byte("er"))
	_ = c.Sync()
	_ = c.Close()
	if n, err := v.IncomingSize("01UP"); err != nil || n != 5 {
		t.Fatalf("IncomingSize = %d, %v", n, err)
	}
	if ids, _ := v.Incoming(); !slices.Equal(ids, []string{"01UP"}) {
		t.Errorf("Incoming = %v", ids)
	}
	p, err := v.Publish("01UP", "a.mp4")
	if err != nil || p != "a (3).mp4" {
		t.Fatalf("Publish = %q, %v", p, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "library", "a (3).mp4")); string(b) != "newer" {
		t.Errorf("published %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "library", "a.mp4")); string(b) != "old" {
		t.Errorf("overwrote a.mp4: %q", b)
	}
	if ids, _ := v.Incoming(); len(ids) != 0 {
		t.Errorf("incoming left: %v", ids)
	}
	c, _ = v.CreateIncoming("01NOEXT")
	_ = c.Close()
	write(t, filepath.Join(dir, "library", "README"), "x")
	if p, err := v.Publish("01NOEXT", "README"); err != nil || p != "README (2)" {
		t.Errorf("Publish without extension = %q, %v", p, err)
	}
	for _, id := range []string{"../library/a.mp4", "a/b", ".x"} {
		if _, err := v.AppendIncoming(id); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("AppendIncoming(%q) = %v", id, err)
		}
	}
	if err := v.RemoveIncoming("01NONE"); err != nil {
		t.Errorf("RemoveIncoming of none: %v", err)
	}
	if _, err := v.IncomingSize("01NONE"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("IncomingSize of none: %v", err)
	}
	if free, err := v.Free(); err != nil || free <= 0 {
		t.Errorf("Free = %d, %v", free, err)
	}
}

// An incoming file is named by an upload id, never a path; a published name is a base name; a volume is a folder.
func TestRefusals(t *testing.T) {
	v, dir := open(t)
	for _, id := range []string{"", "../x", ".hidden", `a\b`} {
		if _, err := v.IncomingSize(id); err == nil {
			t.Errorf("IncomingSize(%q): no error", id)
		}
		if err := v.RemoveIncoming(id); err == nil {
			t.Errorf("RemoveIncoming(%q): no error", id)
		}
		if _, err := v.Publish(id, "a.txt"); err == nil {
			t.Errorf("Publish(%q): no error", id)
		}
	}
	for _, name := range []string{"../a.txt", "sub/a.txt", "/abs.txt"} {
		if _, err := v.Publish("01UP", name); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("Publish as %q: %v", name, err)
		}
	}
	if err := v.RemoveIncoming("01GONE"); err != nil {
		t.Errorf("RemoveIncoming of nothing: %v", err)
	}
	if free, err := v.Free(); err != nil || free <= 0 {
		t.Errorf("Free = %d, %v", free, err)
	}
	file := filepath.Join(dir, "a-file")
	write(t, file, "x")
	if _, err := Open(file); err == nil {
		t.Error("Open on a file: no error")
	}
}

// A file opens for reading inside the library only: .., absolute paths and symlinks pointing out are not found, and the
// file comes as an *os.File, so a response sends it by sendfile.
func TestOpenStaysInTheLibrary(t *testing.T) {
	v, dir := open(t)
	write(t, filepath.Join(dir, "kipitshare.db"), "secret")
	write(t, filepath.Join(dir, "other", "x"), "x")
	write(t, filepath.Join(dir, "library", "films", "a.mp4"), "movie")
	if err := os.Symlink(filepath.Join(dir, "other"), filepath.Join(dir, "library", "link")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../kipitshare.db", "/etc/hosts", filepath.Join(dir, "kipitshare.db"), "link/x", "films/../../kipitshare.db", "", "nope"} {
		if f, err := v.Open(p); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("Open(%q) = %v, want ErrNotFound", p, err)
			if f != nil {
				_ = f.Close()
			}
		}
	}
	f, err := v.Open("films/a.mp4")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, ok := f.(*os.File); !ok {
		t.Errorf("Open gives %T, want *os.File", f)
	}
	if info, err := f.Stat(); err != nil || info.Size() != 5 {
		t.Errorf("stat: %v %v", info, err)
	}
}

// A file's version changes when it is written again, at the same size too, or replaced by another keeping its mtime;
// the one listed is the one asked for. A path out of the library has none.
func TestVersion(t *testing.T) {
	v, dir := open(t)
	p := filepath.Join(dir, "library", "a.mp4")
	at := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	put := func(path, body string, at time.Time) string {
		t.Helper()
		write(t, path, body)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		_ = os.Rename(path, p)
		got, err := v.Version("a.mp4")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	first := put(p, "aa", at)
	if list, _ := v.List(); len(list) != 1 || list[0].Version != first {
		t.Errorf("listed %+v, want version %s", list, first)
	}
	if err := os.Chmod(p, 0o640); err != nil {
		t.Fatal(err)
	}
	if got, _ := v.Version("a.mp4"); got != first {
		t.Error("changed with its mode alone")
	}
	if put(p, "bb", at.Add(time.Millisecond)) == first {
		t.Error("the same once rewritten")
	}
	if put(p+".new", "cc", at) == first {
		t.Error("the same once replaced with its mtime kept")
	}
	if _, err := v.Version("../kipitshare.db"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("out of the library: %v", err)
	}
	if _, err := v.Version("nope"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no such file: %v", err)
	}
}
