package library

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

var errDisk = errors.New("disk on fire")

// broken is the fakes failing at the one method named at.
type broken struct {
	*fakeRepo
	vol *fakeVol
	at  string
}

func (b *broken) fail(m string) error {
	if b.at == m {
		return errDisk
	}
	return nil
}

type brokenVol struct{ *broken }

func (v brokenVol) List() ([]domain.Entry, error) {
	if err := v.fail("List"); err != nil {
		return nil, err
	}
	return v.vol.List()
}
func (v brokenVol) Open(p string) (domain.Content, error) {
	if err := v.fail("Open"); err != nil {
		return nil, err
	}
	return v.vol.Open(p)
}
func (v brokenVol) Version(p string) (string, error) { return v.vol.Version(p) }
func (v brokenVol) Remove(p string) error            { return v.vol.Remove(p) }
func (v brokenVol) Prune(dir string) error           { return v.vol.Prune(dir) }
func (v brokenVol) Incoming() ([]string, error) {
	if err := v.fail("Incoming"); err != nil {
		return nil, err
	}
	return v.vol.Incoming()
}
func (v brokenVol) CreateIncoming(id string) (domain.Chunk, error) {
	if err := v.fail("CreateIncoming"); err != nil {
		return nil, err
	}
	return v.vol.CreateIncoming(id)
}
func (v brokenVol) AppendIncoming(id string) (domain.Chunk, error) {
	if err := v.fail("AppendIncoming"); err != nil {
		return nil, err
	}
	return v.vol.AppendIncoming(id)
}
func (v brokenVol) IncomingSize(id string) (int64, error) {
	if err := v.fail("IncomingSize"); err != nil {
		return 0, err
	}
	return v.vol.IncomingSize(id)
}
func (v brokenVol) RemoveIncoming(id string) error { return v.vol.RemoveIncoming(id) }
func (v brokenVol) Publish(id, name string) (string, error) {
	if err := v.fail("Publish"); err != nil {
		return "", err
	}
	return v.vol.Publish(id, name)
}
func (v brokenVol) Free() (int64, error) {
	if err := v.fail("Free"); err != nil {
		return 0, err
	}
	return v.vol.Free()
}

func (b *broken) ListFiles(c context.Context) ([]domain.File, error) {
	if err := b.fail("ListFiles"); err != nil {
		return nil, err
	}
	return b.fakeRepo.ListFiles(c)
}
func (b *broken) ListUploads(c context.Context, owner string) ([]domain.Upload, error) {
	if err := b.fail("ListUploads"); err != nil {
		return nil, err
	}
	return b.fakeRepo.ListUploads(c, owner)
}
func (b *broken) AddUpload(c context.Context, u domain.Upload) error {
	if err := b.fail("AddUpload"); err != nil {
		return err
	}
	return b.fakeRepo.AddUpload(c, u)
}
func (b *broken) TouchUpload(c context.Context, id string, at time.Time) error {
	if err := b.fail("TouchUpload"); err != nil {
		return err
	}
	return b.fakeRepo.TouchUpload(c, id, at)
}

// A failing disk or database reaches the caller, never taken for an empty answer.
func TestPortFailures(t *testing.T) {
	put := func(s *Service, _ string) error {
		_, err := s.Put(ctx(), "a.bin", 2, strings.NewReader("ab"))
		return err
	}
	create := func(s *Service, _ string) error { _, err := s.CreateUpload(ctx(), "me", "b.bin", 2); return err }
	patch := func(s *Service, id string) error {
		_, _, err := s.Patch(ctx(), "me", id, 0, strings.NewReader("ab"))
		return err
	}
	for _, tt := range []struct {
		at string
		op func(*Service, string) error
	}{
		{"List", func(s *Service, _ string) error { return s.Scan(ctx()) }},
		{"ListFiles", func(s *Service, _ string) error { return s.Scan(ctx()) }},
		{"Incoming", func(s *Service, _ string) error { return s.Sweep(ctx()) }},
		{"ListUploads", func(s *Service, _ string) error { return s.Sweep(ctx()) }},
		{"ListUploads", func(s *Service, _ string) error { _, err := s.Uploads(ctx(), "me"); return err }},
		{"Free", put}, {"Free", create},
		{"CreateIncoming", put}, {"CreateIncoming", create},
		{"Publish", put}, {"Publish", patch},
		{"AddUpload", create},
		{"AppendIncoming", patch},
		{"IncomingSize", patch},
		{"TouchUpload", patch},
	} {
		b := &broken{fakeRepo: &fakeRepo{}, vol: newVol()}
		s := NewService(b, brokenVol{b}, newClock(), discard())
		u, err := s.CreateUpload(ctx(), "me", "u.bin", 2)
		if err != nil {
			t.Fatal(err)
		}
		b.at = tt.at
		if err := tt.op(s, u.ID); !errors.Is(err, errDisk) {
			t.Errorf("%s failing: %v", tt.at, err)
		}
	}
}

// Run scans every interval, says when a scan fails, and stops with its context.
func TestRun(t *testing.T) {
	var logs bytes.Buffer
	c, cancel := context.WithCancel(ctx())
	calls := 0
	r := &hookRepo{fakeRepo: &fakeRepo{}, listed: func() error {
		if calls++; calls == 2 {
			cancel()
		}
		return errDisk
	}}
	s := NewService(r, newVol(), newClock(), slog.New(slog.NewTextHandler(&logs, nil)))
	s.Run(c, time.Nanosecond)
	if n := strings.Count(logs.String(), "disk on fire"); n != 1 {
		t.Errorf("warned %d times: %s", n, logs.String())
	}
}

type hookRepo struct {
	*fakeRepo
	listed func() error
}

func (r *hookRepo) ListFiles(context.Context) ([]domain.File, error) { return nil, r.listed() }
