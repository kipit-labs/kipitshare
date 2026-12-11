package library

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// A dropped file still being copied (its size changing, or named .part) isn't listed; it appears once its size and
// mtime stayed the same for 10 s. Hidden and partial files never do.
func TestDropListedOnceSettled(t *testing.T) {
	s, _, v, c := newService(t)
	t0 := c.Now()
	v.put("films/a.mkv", 1, t0)
	v.put("b.mp4.part", 9, t0)
	v.put("c.tmp", 9, t0)
	v.put("Movie.CRDOWNLOAD", 9, t0)
	v.put(".hidden/d.mp4", 9, t0)
	v.put("e/.f.mp4", 9, t0)
	scan := func() {
		t.Helper()
		if err := s.Scan(ctx()); err != nil {
			t.Fatal(err)
		}
	}
	scan()
	c.add(5 * time.Second)
	v.put("films/a.mkv", 2, c.Now()) // still growing
	scan()
	c.add(7 * time.Second) // 7 s unchanged
	scan()
	if got := paths(t, s); len(got) != 0 {
		t.Fatalf("listed while copying: %v", got)
	}
	c.add(4 * time.Second) // 11 s unchanged
	scan()
	list, _ := s.List(ctx())
	if len(list) != 1 || list[0].Path != "films/a.mkv" || list[0].Size != 2 || list[0].Origin != domain.OriginDrop {
		t.Fatalf("after settling: %+v", list)
	}
	c.add(time.Hour)
	scan()
	scan()
	if got := paths(t, s); !slices.Equal(got, []string{"films/a.mkv"}) {
		t.Errorf("hidden or partial listed: %v", got)
	}
}

// A file gone from the volume is marked missing, and back when the same path and size come back.
func TestMissingAndBack(t *testing.T) {
	s, _, v, c := newService(t)
	v.put("a.mp4", 5, c.Now())
	for range 2 {
		_ = s.Scan(ctx())
		c.add(11 * time.Second)
	}
	_ = v.Remove("a.mp4")
	_ = s.Scan(ctx())
	list, _ := s.List(ctx())
	if len(list) != 1 || list[0].MissingAt == nil {
		t.Fatalf("gone: %+v", list)
	}
	v.put("a.mp4", 6, c.Now())
	_ = s.Scan(ctx())
	if list, _ = s.List(ctx()); list[0].MissingAt == nil {
		t.Error("another file on its path brought it back")
	}
	v.put("a.mp4", 5, c.Now())
	_ = s.Scan(ctx())
	if list, _ = s.List(ctx()); list[0].MissingAt != nil {
		t.Errorf("same path and size: still missing %+v", list[0])
	}
}

// A dropped file whose path an upload takes first is the upload's, without an error.
func TestDropMeetsUpload(t *testing.T) {
	s, r, v, c := newService(t)
	v.put("a.mp4", 1, c.Now())
	_ = s.Scan(ctx())
	_ = r.AddFile(ctx(), domain.File{ID: "01UP", Path: "a.mp4", Size: 1, Origin: domain.OriginUpload})
	c.add(11 * time.Second)
	if err := s.Scan(ctx()); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(ctx()); len(list) != 1 || list[0].Origin != domain.OriginUpload {
		t.Errorf("list %+v", list)
	}
}

func TestDelete(t *testing.T) {
	s, _, v, _ := newService(t)
	f, err := s.Put(ctx(), "a.mp4", 3, strings.NewReader("abc"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx(), f.ID); err != nil {
		t.Fatal(err)
	}
	if got := paths(t, s); len(got) != 0 {
		t.Errorf("listed after delete: %v", got)
	}
	if list, _ := v.List(); len(list) != 0 {
		t.Errorf("on the volume after delete: %v", list)
	}
	if err := s.Delete(ctx(), f.ID); !is(err, domain.ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
}

// The sweep drops uploads idle for a day and incoming files nothing owns, never one a request is writing.
func TestSweep(t *testing.T) {
	s, r, v, c := newService(t)
	old, _ := s.CreateUpload(ctx(), "me", "old.mp4", 10)
	c.add(23 * time.Hour)
	fresh, _ := s.CreateUpload(ctx(), "me", "fresh.mp4", 10)
	gone, _ := s.CreateUpload(ctx(), "me", "gone.mp4", 10)
	_ = v.RemoveIncoming(gone.ID)
	_, _ = v.CreateIncoming("01ORPHAN")
	_, _ = v.CreateIncoming("01WRITING")
	s.writing.Store("01WRITING", true)
	c.add(2 * time.Hour)
	if err := s.Sweep(ctx()); err != nil {
		t.Fatal(err)
	}
	ids, _ := v.Incoming()
	slices.Sort(ids)
	want := []string{"01WRITING", fresh.ID}
	slices.Sort(want)
	if !slices.Equal(ids, want) {
		t.Errorf("incoming = %v, want %v", ids, want)
	}
	ups, _ := r.ListUploads(ctx(), "")
	if len(ups) != 1 || ups[0].ID != fresh.ID {
		t.Errorf("uploads = %+v (old %s)", ups, old.ID)
	}
}

func TestNames(t *testing.T) {
	for name, ok := range map[string]bool{
		"Summer trip 2026.mp4": true, "é.mkv": true, strings.Repeat("a", 255): true,
		"": false, ".hidden": false, "a/b": false, `a\b`: false, "a\nb": false, "a\x7fb": false, strings.Repeat("a", 256): false,
		"\xff.mp4": false, "..": false,
	} {
		if validName(name) != ok {
			t.Errorf("validName(%q) = %v", name, !ok)
		}
	}
}

// Deleting a folder deletes every listed file under it, in its subfolders too, then the folders left empty; a
// neighbour sharing its name's start and a copy still under way stay.
func TestDeleteFolder(t *testing.T) {
	s, _, v, c := newService(t)
	for _, p := range []string{"films/a.mkv", "films/old/b.mkv", "films2/c.mkv", "d.mp4"} {
		v.put(p, 1, c.Now())
	}
	for range 2 {
		_ = s.Scan(ctx())
		c.add(11 * time.Second)
	}
	v.put("films/e.mkv.part", 1, c.Now())
	if err := s.DeleteFolder(ctx(), "films"); err != nil {
		t.Fatal(err)
	}
	if got := paths(t, s); !slices.Equal(got, []string{"d.mp4", "films2/c.mkv"}) {
		t.Errorf("listed after: %v", got)
	}
	left, _ := v.List()
	var on []string
	for _, e := range left {
		on = append(on, e.Path)
	}
	slices.Sort(on)
	if !slices.Equal(on, []string{"d.mp4", "films/e.mkv.part", "films2/c.mkv"}) {
		t.Errorf("on the volume after: %v", on)
	}
	if !slices.Equal(v.pruned, []string{"films"}) {
		t.Errorf("pruned %v", v.pruned)
	}
	for _, f := range []string{"films", "", "/", "nope", "films2/c.mkv"} {
		if err := s.DeleteFolder(ctx(), f); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%q: %v", f, err)
		}
	}
}
