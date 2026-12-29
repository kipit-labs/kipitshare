package sqlite

import (
	"context"
	"errors"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/ids"
)

var _ domain.ShareRepository = (*Store)(nil)

type shareRow struct {
	bun.BaseModel `bun:"table:shares,alias:s"`

	ID               string `bun:"id,pk"`
	FileID           string
	CreatedBy        string `bun:",nullzero"`
	DisplayName      string
	PasswordHash     string
	Password         string `bun:",notnull"`
	MaxDownloads     *int
	Downloads        int `bun:",notnull"`
	ExpiresAt        time.Time
	DeleteFileOnEnd  bool `bun:",notnull"`
	NotifyOnDownload bool `bun:",notnull"`
	EndedAt          *time.Time
	EndReason        string `bun:",notnull"`
	FailedAttempts   int    `bun:",notnull"`
	LockedAt         *time.Time
	CreatedAt        time.Time
	Visits           int   `bun:",notnull"`
	BytesSent        int64 `bun:",notnull"`
	SendingMs        int64 `bun:",notnull"`
	LastSentAt       *time.Time
	File             *fileRow       `bun:"rel:belongs-to,join:file_id=id"`
	Items            []shareFileRow `bun:"rel:has-many,join:id=share_id"`
}

type shareFileRow struct {
	bun.BaseModel `bun:"table:share_files,alias:sf"`

	ShareID   string   `bun:"share_id,pk"`
	Position  int      `bun:"position,pk"`
	FileID    string   `bun:"file_id"`
	Downloads int      `bun:",notnull"`
	File      *fileRow `bun:"rel:belongs-to,join:file_id=id"`
}

func (r shareRow) domain() domain.Share {
	s := domain.Share{ID: r.ID, FileID: r.FileID, CreatedBy: r.CreatedBy, DisplayName: r.DisplayName, PasswordHash: r.PasswordHash, Password: r.Password,
		MaxDownloads: r.MaxDownloads, Downloads: r.Downloads, ExpiresAt: r.ExpiresAt, DeleteFileOnEnd: r.DeleteFileOnEnd,
		NotifyOnDownload: r.NotifyOnDownload, EndedAt: r.EndedAt,
		EndReason: domain.EndReason(r.EndReason), FailedAttempts: r.FailedAttempts, LockedAt: r.LockedAt, CreatedAt: r.CreatedAt,
		Visits: r.Visits, BytesSent: r.BytesSent, Sending: time.Duration(r.SendingMs) * time.Millisecond, LastSentAt: r.LastSentAt}
	if r.File != nil {
		s.File = r.File.domain()
	}
	for _, it := range r.Items {
		if it.File != nil {
			s.Files = append(s.Files, it.File.domain())
			s.FileDownloads = append(s.FileDownloads, it.Downloads)
		}
	}
	return s
}

type sessionDLRow struct {
	bun.BaseModel `bun:"table:download_sessions,alias:ds"`

	ID         string `bun:"id,pk"`
	TokenHash  string
	ShareID    string
	IP         string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt time.Time
	CountedAt  *time.Time
}

type eventRow struct {
	bun.BaseModel `bun:"table:events,alias:e"`

	ID      string `bun:"id,pk"`
	Kind    string
	ShareID string
	FileID  string
	IP      string
	Detail  string
	At      time.Time
}

// event writes e in the change it records.
func event(ctx context.Context, db bun.IDB, e domain.Event) error {
	row := eventRow{ID: ids.New(), Kind: string(e.Kind), ShareID: e.ShareID, FileID: e.FileID, IP: e.IP, Detail: e.Detail, At: stamp(e.At)}
	_, err := db.NewInsert().Model(&row).Exec(ctx)
	return err
}

func (s *Store) AddEvent(ctx context.Context, e domain.Event) error {
	return mapErr(event(ctx, s.db, e))
}

func (s *Store) AddShare(ctx context.Context, sh domain.Share) error {
	row := shareRow{ID: sh.ID, FileID: sh.FileID, CreatedBy: sh.CreatedBy, DisplayName: sh.DisplayName, PasswordHash: sh.PasswordHash, Password: sh.Password,
		MaxDownloads: sh.MaxDownloads, ExpiresAt: stamp(sh.ExpiresAt), DeleteFileOnEnd: sh.DeleteFileOnEnd,
		NotifyOnDownload: sh.NotifyOnDownload, CreatedAt: stamp(sh.CreatedAt)}
	items := []shareFileRow{{ShareID: sh.ID, FileID: sh.FileID}}
	if len(sh.Files) > 0 {
		items = make([]shareFileRow, len(sh.Files))
		for i, f := range sh.Files {
			items[i] = shareFileRow{ShareID: sh.ID, Position: i, FileID: f.ID}
		}
	}
	return mapErr(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
			return err
		}
		_, err := tx.NewInsert().Model(&items).Exec(ctx)
		return err
	}))
}

// withFiles loads a share's files with it, in order.
func withFiles(q *bun.SelectQuery) *bun.SelectQuery {
	return q.Relation("File").Relation("Items", func(q *bun.SelectQuery) *bun.SelectQuery { return q.Order("sf.position") }).Relation("Items.File")
}

func (s *Store) GetShare(ctx context.Context, id string) (domain.Share, error) {
	var r shareRow
	err := withFiles(s.db.NewSelect().Model(&r)).Where("s.id = ?", id).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) ListShares(ctx context.Context) ([]domain.Share, error) {
	var rows []shareRow
	err := withFiles(s.db.NewSelect().Model(&rows)).Order("s.created_at DESC", "s.id DESC").Scan(ctx)
	out := make([]domain.Share, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

// end ends the shares q picks among those still on, for reason at at, with their events. ended_at is at, or the
// share's own end date for expired ones.
func end(ctx context.Context, tx bun.Tx, q func(*bun.UpdateQuery) *bun.UpdateQuery, reason domain.EndReason, at time.Time) error {
	var ended []struct {
		ID     string
		FileID string
	}
	upd := tx.NewUpdate().Model((*shareRow)(nil)).Set("end_reason = ?", reason).Set("password = ''").Where("ended_at IS NULL")
	if reason == domain.EndExpired {
		upd = upd.Set("ended_at = expires_at")
	} else {
		upd = upd.Set("ended_at = ?", stamp(at))
	}
	if err := q(upd).Returning("id, file_id").Scan(ctx, &ended); err != nil {
		return err
	}
	for _, e := range ended {
		if err := event(ctx, tx, domain.Event{Kind: domain.EventEnded, ShareID: e.ID, FileID: e.FileID, Detail: string(reason), At: at}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) EndShare(ctx context.Context, id string, reason domain.EndReason, at time.Time) error {
	return mapErr(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if n, err := tx.NewSelect().Model((*shareRow)(nil)).Where("id = ?", id).Count(ctx); err != nil || n == 0 {
			return errors.Join(err, domain.ErrNotFound)
		}
		return end(ctx, tx, func(q *bun.UpdateQuery) *bun.UpdateQuery { return q.Where("id = ?", id) }, reason, at)
	}))
}

func (s *Store) EndExpired(ctx context.Context, now time.Time) error {
	return mapErr(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return end(ctx, tx, func(q *bun.UpdateQuery) *bun.UpdateQuery { return q.Where("expires_at <= ?", stamp(now)) }, domain.EndExpired, now)
	}))
}

func (s *Store) FailPassword(ctx context.Context, id, ip string, at time.Time) (bool, error) {
	var locked bool
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var r shareRow
		err := tx.NewUpdate().Model(&r).
			Set("failed_attempts = failed_attempts + 1").
			Set("locked_at = CASE WHEN locked_at IS NULL AND failed_attempts + 1 >= ? THEN ? ELSE locked_at END", domain.LockAfter, stamp(at)).
			Where("id = ?", id).Returning("file_id, failed_attempts, locked_at").Scan(ctx)
		if err != nil {
			return err
		}
		locked = r.LockedAt != nil
		e := domain.Event{Kind: domain.EventWrongPassword, ShareID: id, FileID: r.FileID, IP: ip, At: at}
		if err := event(ctx, tx, e); err != nil {
			return err
		}
		if r.FailedAttempts == domain.LockAfter {
			e.Kind = domain.EventLocked
			return event(ctx, tx, e)
		}
		return nil
	})
	return locked, mapErr(err)
}

// on is the SQL for a share still on: not ended, not past its end date.
const on = "ended_at IS NULL AND expires_at > ?"

// sharesOf is the SQL selecting the shares of the file f, as o.
const sharesOf = "shares AS o JOIN share_files AS x ON x.share_id = o.id WHERE x.file_id = f.id"

func (s *Store) FilesToDelete(ctx context.Context, now time.Time) ([]domain.File, error) {
	var rows []fileRow
	err := s.db.NewSelect().Model(&rows).Where("f.deleted_at IS NULL").
		Where("NOT EXISTS (SELECT 1 FROM "+sharesOf+" AND o."+on+")", stamp(now)).
		Where("NOT EXISTS (SELECT 1 FROM "+sharesOf+" AND EXISTS (SELECT 1 FROM download_sessions AS d WHERE d.share_id = o.id AND d.expires_at > ?))", stamp(now)).
		Where("(SELECT o.delete_file_on_end FROM " + sharesOf + " ORDER BY COALESCE(o.ended_at, o.expires_at) DESC, o.id DESC LIMIT 1) = 1").
		Scan(ctx)
	out := make([]domain.File, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) ActiveShares(ctx context.Context, now, since time.Time, serving []string) (int, error) {
	q := s.db.NewSelect().Model((*shareRow)(nil)).WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
		q = q.Where("(s."+on+" AND s.locked_at IS NULL AND NOT EXISTS (SELECT 1 FROM share_files AS x JOIN files AS f ON f.id = x.file_id"+
			" WHERE x.share_id = s.id AND f.missing_at IS NOT NULL))", stamp(now)).
			WhereOr("EXISTS (SELECT 1 FROM download_sessions WHERE share_id = s.id AND last_used_at > ?)", stamp(since))
		if len(serving) > 0 {
			q = q.WhereOr("s.id IN (?)", bun.List(serving))
		}
		return q
	})
	n, err := q.Count(ctx)
	return n, mapErr(err)
}

func (s *Store) AddDownloadSession(ctx context.Context, d domain.DownloadSession) error {
	row := sessionDLRow{ID: d.ID, TokenHash: d.TokenHash, ShareID: d.ShareID, IP: d.IP, CreatedAt: stamp(d.CreatedAt),
		ExpiresAt: stamp(d.ExpiresAt), LastUsedAt: stamp(d.LastUsedAt)}
	return mapErr(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
			return err
		}
		return affected(tx.NewUpdate().Model((*shareRow)(nil)).Set("visits = visits + 1").Where("id = ?", d.ShareID).Exec(ctx))
	}))
}

func (s *Store) DownloadSession(ctx context.Context, shareID, tokenHash string, now time.Time) (domain.DownloadSession, error) {
	var r sessionDLRow
	err := s.db.NewSelect().Model(&r).Where("share_id = ? AND token_hash = ? AND expires_at > ?", shareID, tokenHash, stamp(now)).Scan(ctx)
	return domain.DownloadSession{ID: r.ID, TokenHash: r.TokenHash, ShareID: r.ShareID, IP: r.IP, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt,
		LastUsedAt: r.LastUsedAt, CountedAt: r.CountedAt}, mapErr(err)
}

func (s *Store) TouchDownloadSession(ctx context.Context, id string, used, expires time.Time) error {
	return affected(s.db.NewUpdate().Model((*sessionDLRow)(nil)).Set("last_used_at = ?, expires_at = ?", stamp(used), stamp(expires)).
		Where("id = ?", id).Exec(ctx))
}

func (s *Store) Forget(ctx context.Context, sessions, events time.Time) error {
	if _, err := s.db.NewDelete().Model((*sessionDLRow)(nil)).Where("expires_at < ?", stamp(sessions)).Exec(ctx); err != nil {
		return mapErr(err)
	}
	_, err := s.db.NewDelete().Model((*eventRow)(nil)).Where("at < ?", stamp(events)).Exec(ctx)
	return mapErr(err)
}

func (s *Store) ListEvents(ctx context.Context, before string, limit int) ([]domain.Event, error) {
	var rows []struct {
		eventRow
		DisplayName *string // NULL: no share, or it is gone
		SharePath   *string // the share's file
		Path        *string // the event's file
	}
	q, args := "SELECT e.*, s.display_name, sf.path AS share_path, f.path FROM events AS e"+
		" LEFT JOIN shares AS s ON s.id = e.share_id LEFT JOIN files AS sf ON sf.id = s.file_id LEFT JOIN files AS f ON f.id = e.file_id", []any{}
	if before != "" {
		q, args = q+" WHERE e.id < ?", append(args, before)
	}
	err := s.db.NewRaw(q+" ORDER BY e.id DESC LIMIT ?", append(args, limit)...).Scan(ctx, &rows)
	out := make([]domain.Event, len(rows))
	for i, r := range rows {
		e := domain.Event{ID: r.ID, Kind: domain.EventKind(r.Kind), ShareID: r.ShareID, FileID: r.FileID, IP: r.IP, Detail: r.Detail, At: r.At}
		if r.DisplayName != nil && r.SharePath != nil {
			e.ShareName = domain.Share{DisplayName: *r.DisplayName, File: domain.File{Path: *r.SharePath}}.Name()
		}
		if r.Path != nil {
			e.FilePath = *r.Path
		}
		out[i] = e
	}
	return out, mapErr(err)
}

func (s *Store) UpdateShare(ctx context.Context, sh, was domain.Share, events ...domain.Event) error {
	return mapErr(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		q := tx.NewUpdate().Model((*shareRow)(nil)).
			Set("display_name = ?, password_hash = ?, password = ?", sh.DisplayName, sh.PasswordHash, sh.Password).
			Set("max_downloads = ?, expires_at = ?, delete_file_on_end = ?", sh.MaxDownloads, stamp(sh.ExpiresAt), sh.DeleteFileOnEnd).
			Set("notify_on_download = ?", sh.NotifyOnDownload).
			Set("failed_attempts = ?, locked_at = ?", sh.FailedAttempts, tsp(sh.LockedAt)).
			Set("ended_at = ?, end_reason = ?", tsp(sh.EndedAt), string(sh.EndReason)).
			Where("id = ? AND downloads = ?", sh.ID, was.Downloads)
		if was.EndedAt == nil {
			q = q.Where("ended_at IS NULL")
		} else {
			q = q.Where("ended_at IS NOT NULL")
		}
		if err := affected(q.Exec(ctx)); err != nil {
			if domain.IsKind(err, domain.ErrNotFound) {
				return domain.ErrConflict // counted or ended meanwhile
			}
			return err
		}
		for _, e := range events {
			if err := event(ctx, tx, e); err != nil {
				return err
			}
		}
		return nil
	}))
}
