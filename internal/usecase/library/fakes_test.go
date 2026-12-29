package library

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"path"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time      { return c.t }
func (c *fakeClock) add(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *fakeClock               { return &fakeClock{time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)} }
func discard() *slog.Logger              { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
func ctx() context.Context               { return context.Background() }
func is(err error, target error) bool    { return domain.IsKind(err, target) }

type fakeRepo struct {
	mu      sync.Mutex
	files   []domain.File // deleted ones dropped
	uploads map[string]domain.Upload
}

func (r *fakeRepo) ListFiles(context.Context) ([]domain.File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.files), nil
}

func (r *fakeRepo) find(id string) int {
	return slices.IndexFunc(r.files, func(f domain.File) bool { return f.ID == id })
}

func (r *fakeRepo) GetFile(_ context.Context, id string) (domain.File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := r.find(id); i >= 0 {
		return r.files[i], nil
	}
	return domain.File{}, domain.ErrNotFound
}

func (r *fakeRepo) AddFile(_ context.Context, f domain.File) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if slices.ContainsFunc(r.files, func(g domain.File) bool { return g.Path == f.Path }) {
		return domain.ErrConflict
	}
	r.files = append(r.files, f)
	return nil
}

func (r *fakeRepo) SetMissing(_ context.Context, id string, at *time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := r.find(id); i >= 0 {
		r.files[i].MissingAt = at
		return nil
	}
	return domain.ErrNotFound
}

func (r *fakeRepo) DeleteFile(_ context.Context, id string, _ time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := r.find(id); i >= 0 {
		r.files = slices.Delete(r.files, i, i+1)
		return nil
	}
	return domain.ErrNotFound
}

func (r *fakeRepo) SetSHA256(_ context.Context, id, sum, of string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := r.find(id); i >= 0 {
		r.files[i].SHA256, r.files[i].SHA256Of = sum, of
		return nil
	}
	return domain.ErrNotFound
}

func (r *fakeRepo) AddUpload(_ context.Context, u domain.Upload) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.uploads == nil {
		r.uploads = map[string]domain.Upload{}
	}
	r.uploads[u.ID] = u
	return nil
}

func (r *fakeRepo) GetUpload(_ context.Context, id string) (domain.Upload, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.uploads[id]; ok {
		return u, nil
	}
	return domain.Upload{}, domain.ErrNotFound
}

func (r *fakeRepo) ListUploads(_ context.Context, owner string) ([]domain.Upload, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Upload
	for _, u := range r.uploads {
		if owner == "" || u.OwnerID == owner {
			out = append(out, u)
		}
	}
	return out, nil
}

func (r *fakeRepo) TouchUpload(_ context.Context, id string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.uploads[id]
	if !ok {
		return domain.ErrNotFound
	}
	u.UpdatedAt = at
	r.uploads[id] = u
	return nil
}

func (r *fakeRepo) DeleteUpload(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.uploads, id)
	return nil
}

// fakeVol is a volume in memory. Its writes fail with ENOSPC once it holds full bytes in all (0: never).
type fakeVol struct {
	mu       sync.Mutex
	entries  map[string]domain.Entry
	incoming map[string]*bytes.Buffer
	free     int64
	full     int
	pruned   []string
	opened   []string // the library files opened, in order
	reading  func()   // called at each read of one
}

func newVol() *fakeVol {
	return &fakeVol{entries: map[string]domain.Entry{}, incoming: map[string]*bytes.Buffer{}, free: 100 << 30}
}

func (v *fakeVol) put(p string, size int64, mtime time.Time) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.entries[p] = domain.Entry{Path: p, Size: size, MTime: mtime, Version: fmt.Sprint(size, mtime.UnixNano())}
}

// content is a library file of the fake: its size in zeros.
type content struct {
	io.ReadSeeker
	v *fakeVol
}

func (c content) Read(b []byte) (int, error) {
	if c.v.reading != nil {
		c.v.reading()
	}
	return c.ReadSeeker.Read(b)
}
func (content) Close() error               { return nil }
func (content) Stat() (fs.FileInfo, error) { return nil, fs.ErrInvalid }

func (v *fakeVol) Open(p string) (domain.Content, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.opened = append(v.opened, p)
	e, ok := v.entries[p]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return content{bytes.NewReader(make([]byte, e.Size)), v}, nil
}

func (v *fakeVol) Version(p string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if e, ok := v.entries[p]; ok {
		return e.Version, nil
	}
	return "", fs.ErrNotExist
}

func (v *fakeVol) List() ([]domain.Entry, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []domain.Entry
	for _, e := range v.entries {
		out = append(out, e)
	}
	return out, nil
}

func (v *fakeVol) Remove(p string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.entries, p)
	return nil
}

func (v *fakeVol) Prune(dir string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.pruned = append(v.pruned, dir)
	return nil
}

func (v *fakeVol) Incoming() ([]string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var ids []string
	for id := range v.incoming {
		ids = append(ids, id)
	}
	return ids, nil
}

type chunk struct {
	v  *fakeVol
	id string
}

func (c chunk) Write(b []byte) (int, error) {
	c.v.mu.Lock()
	defer c.v.mu.Unlock()
	buf := c.v.incoming[c.id]
	if c.v.full > 0 && buf.Len()+len(b) > c.v.full {
		n := c.v.full - buf.Len()
		buf.Write(b[:n])
		return n, syscall.ENOSPC
	}
	return buf.Write(b)
}
func (chunk) Sync() error  { return nil }
func (chunk) Close() error { return nil }

func (v *fakeVol) CreateIncoming(id string) (domain.Chunk, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.incoming[id]; ok {
		return nil, fs.ErrExist
	}
	v.incoming[id] = &bytes.Buffer{}
	return chunk{v, id}, nil
}

func (v *fakeVol) AppendIncoming(id string) (domain.Chunk, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.incoming[id]; !ok {
		return nil, fs.ErrNotExist
	}
	return chunk{v, id}, nil
}

func (v *fakeVol) IncomingSize(id string) (int64, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if b, ok := v.incoming[id]; ok {
		return int64(b.Len()), nil
	}
	return 0, fs.ErrNotExist
}

func (v *fakeVol) RemoveIncoming(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.incoming, id)
	return nil
}

func (v *fakeVol) Publish(id, name string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	ext := path.Ext(name)
	cand := name
	for n := 2; ; n++ {
		if _, taken := v.entries[cand]; !taken {
			break
		}
		cand = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext)
	}
	v.entries[cand] = domain.Entry{Path: cand, Size: int64(v.incoming[id].Len())}
	delete(v.incoming, id)
	return cand, nil
}

func (v *fakeVol) Free() (int64, error) { return v.free, nil }

func newService(t *testing.T) (*Service, *fakeRepo, *fakeVol, *fakeClock) {
	t.Helper()
	r, v, c := &fakeRepo{}, newVol(), newClock()
	return NewService(r, v, c, discard()), r, v, c
}

func paths(t *testing.T, s *Service) []string {
	t.Helper()
	list, err := s.List(ctx())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range list {
		out = append(out, f.Path)
	}
	slices.Sort(out)
	return out
}

// cut is a body that gives n bytes, then fails as a dropped connection does.
type cut struct{ n int }

func (c *cut) Read(b []byte) (int, error) {
	if c.n == 0 {
		return 0, io.ErrUnexpectedEOF
	}
	k := min(c.n, len(b))
	for i := range k {
		b[i] = 'x'
	}
	c.n -= k
	return k, nil
}
