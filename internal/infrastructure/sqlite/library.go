package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

var _ domain.FileRepository = (*Store)(nil)

type fileRow struct {
	bun.BaseModel `bun:"table:files,alias:f"`

	ID        string `bun:"id,pk"`
	Path      string
	Size      int64
	MTime     time.Time `bun:"mtime"`
	Origin    string
	CreatedAt time.Time
	MissingAt *time.Time
	DeletedAt *time.Time
	SHA256    string `bun:"sha256"`
	SHA256Of  string `bun:"sha256_of"`
	Shares    int    `bun:",scanonly"`
	Downloads int    `bun:",scanonly"`
}

func (r fileRow) domain() domain.File {
	return domain.File{ID: r.ID, Path: r.Path, Size: r.Size, MTime: r.MTime, Origin: domain.Origin(r.Origin), CreatedAt: r.CreatedAt,
		MissingAt: r.MissingAt, DeletedAt: r.DeletedAt, Shares: r.Shares, Downloads: r.Downloads,
		SHA256: r.SHA256, SHA256Of: r.SHA256Of}
}

type uploadRow struct {
	bun.BaseModel `bun:"table:uploads,alias:up"`

	ID        string `bun:"id,pk"`
	OwnerID   string
	Name      string
	Length    int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (r uploadRow) domain() domain.Upload {
	return domain.Upload{ID: r.ID, OwnerID: r.OwnerID, Name: r.Name, Length: r.Length, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func (s *Store) ListFiles(ctx context.Context) ([]domain.File, error) {
	var rows []fileRow
	// shortcut: an expired share counts until the sweeper ends it, a minute at most; pass now when that matters.
	err := s.db.NewSelect().Model(&rows).ColumnExpr("f.*").
		ColumnExpr("(SELECT count(*) FROM "+sharesOf+" AND o.ended_at IS NULL) AS shares").
		ColumnExpr("(SELECT coalesce(sum(x.downloads), 0) FROM share_files AS x WHERE x.file_id = f.id) AS downloads").
		Where("deleted_at IS NULL").Order("created_at DESC", "id DESC").Scan(ctx)
	out := make([]domain.File, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) GetFile(ctx context.Context, id string) (domain.File, error) {
	var r fileRow
	err := s.db.NewSelect().Model(&r).Where("id = ? AND deleted_at IS NULL", id).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) AddFile(ctx context.Context, f domain.File) error {
	row := fileRow{ID: f.ID, Path: f.Path, Size: f.Size, MTime: stamp(f.MTime), Origin: string(f.Origin), CreatedAt: stamp(f.CreatedAt),
		MissingAt: tsp(f.MissingAt)}
	return mapErr(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
			return err
		}
		return event(ctx, tx, domain.Event{Kind: domain.EventKind(f.Origin), FileID: f.ID, Detail: f.Path, At: f.CreatedAt})
	}))
}

// SetMissing writes the event of a file going missing; one coming back writes none.
func (s *Store) SetMissing(ctx context.Context, id string, at *time.Time) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var path string
		err := tx.NewUpdate().Model((*fileRow)(nil)).Set("missing_at = ?", tsp(at)).
			Where("id = ? AND deleted_at IS NULL", id).Returning("path").Scan(ctx, &path)
		if err != nil || at == nil {
			return mapErr(err)
		}
		return event(ctx, tx, domain.Event{Kind: domain.EventMissing, FileID: id, Detail: path, At: *at})
	})
}

// DeleteFile ends the file's shares still on (file_deleted) in the same step.
func (s *Store) DeleteFile(ctx context.Context, id string, at time.Time) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var path string
		if err := tx.NewUpdate().Model((*fileRow)(nil)).Set("deleted_at = ?", stamp(at)).
			Where("id = ? AND deleted_at IS NULL", id).Returning("path").Scan(ctx, &path); err != nil {
			return mapErr(err)
		}
		var ended []string
		if err := tx.NewUpdate().Model((*shareRow)(nil)).Set("ended_at = ?, end_reason = ?", stamp(at), domain.EndFileDeleted).
			Where("id IN (SELECT share_id FROM share_files WHERE file_id = ?) AND ended_at IS NULL", id).Returning("id").Scan(ctx, &ended); err != nil {
			return mapErr(err)
		}
		for _, sid := range ended {
			if err := event(ctx, tx, domain.Event{Kind: domain.EventEnded, ShareID: sid, FileID: id, Detail: string(domain.EndFileDeleted), At: at}); err != nil {
				return err
			}
		}
		return event(ctx, tx, domain.Event{Kind: domain.EventDelete, FileID: id, Detail: path, At: at})
	})
}

func (s *Store) SetSHA256(ctx context.Context, id, sum, of string) error {
	return affected(s.db.NewUpdate().Model((*fileRow)(nil)).Set("sha256 = ?, sha256_of = ?", sum, of).
		Where("id = ? AND deleted_at IS NULL", id).Exec(ctx))
}

func (s *Store) AddUpload(ctx context.Context, u domain.Upload) error {
	row := uploadRow{ID: u.ID, OwnerID: u.OwnerID, Name: u.Name, Length: u.Length, CreatedAt: stamp(u.CreatedAt), UpdatedAt: stamp(u.UpdatedAt)}
	_, err := s.db.NewInsert().Model(&row).Exec(ctx)
	return mapErr(err)
}

func (s *Store) GetUpload(ctx context.Context, id string) (domain.Upload, error) {
	var r uploadRow
	err := s.db.NewSelect().Model(&r).Where("id = ?", id).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) ListUploads(ctx context.Context, ownerID string) ([]domain.Upload, error) {
	var rows []uploadRow
	q := s.db.NewSelect().Model(&rows).Order("created_at", "id")
	if ownerID != "" {
		q = q.Where("owner_id = ?", ownerID)
	}
	err := q.Scan(ctx)
	out := make([]domain.Upload, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) TouchUpload(ctx context.Context, id string, at time.Time) error {
	return affected(s.db.NewUpdate().Model((*uploadRow)(nil)).Set("updated_at = ?", stamp(at)).Where("id = ?", id).Exec(ctx))
}

func (s *Store) DeleteUpload(ctx context.Context, id string) error {
	_, err := s.db.NewDelete().Model((*uploadRow)(nil)).Where("id = ?", id).Exec(ctx)
	return mapErr(err)
}
