package library

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// A streaming upload shows in the library whole or not at all.
func TestPutAllOrNothing(t *testing.T) {
	s, _, v, _ := newService(t)
	if _, err := s.Put(ctx(), "a.mp4", 10, &cut{n: 4}); err == nil {
		t.Fatal("a cut body: no error")
	}
	if _, err := s.Put(ctx(), "a.mp4", 10, strings.NewReader("short")); err == nil {
		t.Fatal("a body shorter than its length: no error")
	}
	if ids, _ := v.Incoming(); len(ids) != 0 || len(paths(t, s)) != 0 {
		t.Fatalf("left: incoming %v, files %v", ids, paths(t, s))
	}
	f, err := s.Put(ctx(), "a.mp4", -1, strings.NewReader("hello"))
	if err != nil || f.Path != "a.mp4" || f.Size != 5 || f.Origin != domain.OriginUpload {
		t.Fatalf("Put = %+v, %v", f, err)
	}
	if f, _ = s.Put(ctx(), "a.mp4", 2, strings.NewReader("hi")); f.Path != "a (2).mp4" {
		t.Errorf("a taken name: %q", f.Path)
	}
	if _, err := s.Put(ctx(), ".env", 1, strings.NewReader("x")); !errors.Is(err, ErrInvalidName) {
		t.Errorf("hidden name: %v", err)
	}
}

// No room: refused up front when the length is known, and cleaned up when the disk fills midway.
func TestNoSpace(t *testing.T) {
	s, _, v, _ := newService(t)
	v.free = reserve + 5
	if _, err := s.Put(ctx(), "a.mp4", 6, strings.NewReader("abcdef")); !errors.Is(err, ErrNoSpace) {
		t.Errorf("Put over the room: %v", err)
	}
	if _, err := s.CreateUpload(ctx(), "me", "a.mp4", 6); !errors.Is(err, ErrNoSpace) {
		t.Errorf("CreateUpload over the room: %v", err)
	}
	v.free, v.full = 100<<30, 3
	if _, err := s.Put(ctx(), "a.mp4", -1, strings.NewReader("abcdef")); !errors.Is(err, ErrNoSpace) {
		t.Errorf("disk full midway: %v", err)
	}
	if ids, _ := v.Incoming(); len(ids) != 0 {
		t.Errorf("incoming left: %v", ids)
	}
}

// An upload broken partway leaves nothing in the library and resumes from its offset.
func TestUploadResumes(t *testing.T) {
	s, _, _, _ := newService(t)
	u, err := s.CreateUpload(ctx(), "me", "film.mp4", 10)
	if err != nil || u.Offset != 0 {
		t.Fatalf("CreateUpload = %+v, %v", u, err)
	}
	u, f, err := s.Patch(ctx(), "me", u.ID, 0, &cut{n: 4})
	if err == nil || f != nil || u.Offset != 4 {
		t.Fatalf("cut PATCH = %+v, %v, %v", u, f, err)
	}
	if got := paths(t, s); len(got) != 0 {
		t.Fatalf("listed before whole: %v", got)
	}
	if got, _ := s.Upload(ctx(), "me", u.ID); got.Offset != 4 {
		t.Errorf("offset = %d", got.Offset)
	}
	_, _, err = s.Patch(ctx(), "me", u.ID, 0, strings.NewReader("xxxx"))
	if e := (*domain.Error)(nil); !errors.As(err, &e) || e.Code != "offset_mismatch" || e.Params["offset"] != int64(4) {
		t.Fatalf("PATCH at a stale offset: %v", err)
	}
	if list, _ := s.Uploads(ctx(), "me"); len(list) != 1 || list[0].Offset != 4 {
		t.Errorf("Uploads = %+v", list)
	}
	u, f, err = s.Patch(ctx(), "me", u.ID, 4, strings.NewReader("yyyyyy and more"))
	if err != nil || f == nil || f.Path != "film.mp4" || f.Size != 10 || u.Offset != 10 {
		t.Fatalf("last PATCH = %+v, %+v, %v", u, f, err)
	}
	if _, err := s.Upload(ctx(), "me", u.ID); !is(err, domain.ErrNotFound) {
		t.Errorf("upload after done: %v", err)
	}
	empty, _ := s.CreateUpload(ctx(), "me", "empty.txt", 0)
	if _, f, err := s.Patch(ctx(), "me", empty.ID, 0, strings.NewReader("")); err != nil || f == nil || f.Size != 0 {
		t.Errorf("empty upload = %+v, %v", f, err)
	}
}

// Someone else's upload isn't found; a second PATCH while one writes is refused; Terminate drops what arrived.
func TestUploadOwnerBusyTerminate(t *testing.T) {
	s, _, v, _ := newService(t)
	u, _ := s.CreateUpload(ctx(), "me", "film.mp4", 10)
	if _, err := s.Upload(ctx(), "you", u.ID); !is(err, domain.ErrNotFound) {
		t.Errorf("another's upload: %v", err)
	}
	if err := s.Terminate(ctx(), "you", u.ID); !is(err, domain.ErrNotFound) {
		t.Errorf("another's terminate: %v", err)
	}
	pr, pw := io.Pipe()
	done := make(chan error)
	go func() { _, _, err := s.Patch(ctx(), "me", u.ID, 0, pr); done <- err }()
	_, _ = pw.Write([]byte("ab")) // the first PATCH is writing
	if _, _, err := s.Patch(ctx(), "me", u.ID, 2, strings.NewReader("cd")); !errors.Is(err, ErrBusy) {
		t.Errorf("second PATCH: %v", err)
	}
	_ = pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := s.Terminate(ctx(), "me", u.ID); err != nil {
		t.Fatal(err)
	}
	if ids, _ := v.Incoming(); len(ids) != 0 {
		t.Errorf("incoming after terminate: %v", ids)
	}
	for _, bad := range []string{"", "a/b"} {
		if _, err := s.CreateUpload(ctx(), "me", bad, 1); !errors.Is(err, ErrInvalidName) {
			t.Errorf("CreateUpload(%q): %v", bad, err)
		}
	}
	if _, err := s.CreateUpload(ctx(), "me", "a", -1); !is(err, domain.ErrInvalid) {
		t.Errorf("negative length: %v", err)
	}
}
