package library

import (
	"context"
	"errors"
	"io"
	"syscall"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/ids"
)

var (
	ErrOffset = domain.Coded(domain.ErrConflict, "offset_mismatch", "the upload isn't at that offset: ask it for its offset")
	ErrBusy   = domain.Coded(domain.ErrConflict, "upload_busy", "another request is writing this upload")
)

// room is ErrNoSpace when n bytes wouldn't leave the reserve free.
func (s *Service) room(n int64) error {
	free, err := s.vol.Free()
	if err != nil {
		return err
	}
	if free-reserve < n {
		return ErrNoSpace
	}
	return nil
}

// noSpace maps the disk filling up to ErrNoSpace.
func noSpace(err error) error {
	if errors.Is(err, syscall.ENOSPC) {
		return ErrNoSpace
	}
	return err
}

// publish moves a whole incoming file into the library and lists it.
func (s *Service) publish(ctx context.Context, id, name string, size int64) (domain.File, error) {
	path, err := s.vol.Publish(id, name)
	if err != nil {
		return domain.File{}, err
	}
	now := s.clock.Now()
	f := domain.File{ID: ids.New(), Path: path, Size: size, MTime: now, Origin: domain.OriginUpload, CreatedAt: now}
	return f, s.repo.AddFile(ctx, f)
}

// Put streams body into the library as name: nothing shows there unless it all arrived. size is the body's length,
// -1 when unknown.
func (s *Service) Put(ctx context.Context, name string, size int64, body io.Reader) (domain.File, error) {
	if !validName(name) {
		return domain.File{}, ErrInvalidName
	}
	if size >= 0 {
		if err := s.room(size); err != nil {
			return domain.File{}, err
		}
	}
	id := ids.New()
	s.writing.Store(id, true)
	defer s.writing.Delete(id)
	c, err := s.vol.CreateIncoming(id)
	if err != nil {
		return domain.File{}, err
	}
	n, err := io.Copy(c, body)
	err = errors.Join(err, c.Sync(), c.Close())
	if err == nil && size >= 0 && n != size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return domain.File{}, errors.Join(noSpace(err), s.vol.RemoveIncoming(id))
	}
	return s.publish(ctx, id, name, n)
}

// CreateUpload starts a resumable upload of length bytes, to be named name.
func (s *Service) CreateUpload(ctx context.Context, owner, name string, length int64) (domain.Upload, error) {
	if !validName(name) {
		return domain.Upload{}, ErrInvalidName
	}
	if length < 0 {
		return domain.Upload{}, domain.ErrInvalid
	}
	if err := s.room(length); err != nil {
		return domain.Upload{}, err
	}
	now := s.clock.Now()
	u := domain.Upload{ID: ids.New(), OwnerID: owner, Name: name, Length: length, CreatedAt: now, UpdatedAt: now}
	// The row before the file: a sweep never takes a file whose row it hasn't read yet.
	if err := s.repo.AddUpload(ctx, u); err != nil {
		return domain.Upload{}, err
	}
	c, err := s.vol.CreateIncoming(u.ID)
	if err != nil {
		return domain.Upload{}, errors.Join(err, s.repo.DeleteUpload(ctx, u.ID))
	}
	return u, c.Close()
}

// Upload is owner's upload id with its offset; someone else's is not found.
func (s *Service) Upload(ctx context.Context, owner, id string) (domain.Upload, error) {
	u, err := s.repo.GetUpload(ctx, id)
	if err != nil {
		return u, err
	}
	if u.OwnerID != owner {
		return domain.Upload{}, domain.ErrNotFound
	}
	if u.Offset, err = s.vol.IncomingSize(id); notExist(err) {
		return domain.Upload{}, errors.Join(domain.ErrNotFound, s.repo.DeleteUpload(ctx, id))
	}
	return u, err
}

// Uploads are owner's uploads under way.
func (s *Service) Uploads(ctx context.Context, owner string) ([]domain.Upload, error) {
	list, err := s.repo.ListUploads(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Upload, 0, len(list))
	for _, u := range list {
		if u.Offset, err = s.vol.IncomingSize(u.ID); err == nil {
			out = append(out, u)
		}
	}
	return out, nil
}

// Patch appends body to owner's upload id, which must be at offset. What arrived stays, the request cut short or
// not: the offset is what is on the disk. Once whole, the upload becomes a file of the library, returned.
func (s *Service) Patch(ctx context.Context, owner, id string, offset int64, body io.Reader) (domain.Upload, *domain.File, error) {
	if _, busy := s.busy.LoadOrStore(id, true); busy {
		return domain.Upload{}, nil, ErrBusy
	}
	defer s.busy.Delete(id)
	u, err := s.Upload(ctx, owner, id)
	if err != nil {
		return u, nil, err
	}
	if offset != u.Offset {
		e := *ErrOffset
		e.Params = map[string]any{"offset": u.Offset}
		return u, nil, &e
	}
	s.writing.Store(id, true)
	defer s.writing.Delete(id)
	c, err := s.vol.AppendIncoming(id)
	if err != nil {
		return u, nil, err
	}
	_, cerr := io.Copy(c, io.LimitReader(body, u.Length-u.Offset))
	cerr = errors.Join(cerr, c.Sync(), c.Close())
	if u.Offset, err = s.vol.IncomingSize(id); err != nil {
		return u, nil, err
	}
	u.UpdatedAt = s.clock.Now()
	if err := s.repo.TouchUpload(ctx, id, u.UpdatedAt); err != nil {
		return u, nil, err
	}
	if cerr != nil {
		return u, nil, noSpace(cerr)
	}
	if u.Offset < u.Length {
		return u, nil, nil
	}
	f, err := s.publish(ctx, id, u.Name, u.Length)
	if err != nil {
		return u, nil, err
	}
	return u, &f, s.repo.DeleteUpload(ctx, id)
}

// Terminate drops owner's upload id and what arrived of it.
func (s *Service) Terminate(ctx context.Context, owner, id string) error {
	if _, err := s.Upload(ctx, owner, id); err != nil {
		return err
	}
	return s.drop(ctx, id)
}

func (s *Service) drop(ctx context.Context, id string) error {
	return errors.Join(s.vol.RemoveIncoming(id), s.repo.DeleteUpload(ctx, id))
}

// Room is how many bytes an upload may take now: the volume's free room less the reserve.
func (s *Service) Room() (int64, error) {
	free, err := s.vol.Free()
	return max(free-reserve, 0), err
}
