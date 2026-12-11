package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

type progressRow struct {
	bun.BaseModel `bun:"table:download_progress,alias:dp"`

	SessionID string `bun:"session_id,pk"`
	Position  int    `bun:"position,pk"`
	Ranges    string `bun:",notnull"`
	DoneAt    *time.Time
}

func (s *Store) Sent(ctx context.Context, d domain.Sent) (bool, error) {
	var counted bool
	at := stamp(d.At)
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		q := tx.NewUpdate().Model((*shareRow)(nil)).Set("bytes_sent = bytes_sent + ?", d.Bytes).
			Set("sending_ms = sending_ms + ?", d.Sending.Milliseconds()).Where("id = ?", d.ShareID)
		if d.Bytes > 0 {
			q = q.Set("last_sent_at = ?", at)
		}
		if err := affected(q.Exec(ctx)); err != nil {
			return err
		}
		if d.End <= d.Start {
			return nil
		}
		whole, err := progress(ctx, tx, d, at)
		if err != nil || !whole {
			return err
		}
		positions := []int{d.Position}
		if d.Position == domain.Archive {
			if positions, err = archived(ctx, tx, d.SessionID, d.Files, at); err != nil {
				return err
			}
		}
		if len(positions) > 0 {
			if _, err := tx.NewUpdate().Model((*shareFileRow)(nil)).Set("downloads = downloads + 1").
				Where("share_id = ? AND position IN (?)", d.ShareID, bun.List(positions)).Exec(ctx); err != nil {
				return err
			}
		}
		counted, err = count(ctx, tx, d.SessionID, d.IP, at)
		return err
	})
	return counted, mapErr(err)
}

// progress adds what d sent to the part of its file the session holds: whether the session holds all of it now, and
// didn't before.
func progress(ctx context.Context, tx bun.Tx, d domain.Sent, at time.Time) (bool, error) {
	r := progressRow{SessionID: d.SessionID, Position: d.Position}
	err := tx.NewSelect().Model(&r).WherePK().Scan(ctx)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return false, err
	case r.DoneAt != nil:
		return false, nil
	}
	ranges := domain.ParseRanges(r.Ranges).Add(d.Start, d.End)
	r.Ranges = ranges.String()
	whole := ranges.Covers(d.Size)
	if whole {
		r.DoneAt = &at
	}
	_, err = tx.NewInsert().Model(&r).On("CONFLICT (session_id, position) DO UPDATE").
		Set("ranges = EXCLUDED.ranges, done_at = EXCLUDED.done_at").Exec(ctx)
	return whole, err
}

// archived marks the session's files 0 to files-1 whole, as an archive of them all came in whole: the positions it
// didn't hold before.
func archived(ctx context.Context, tx bun.Tx, session string, files int, at time.Time) ([]int, error) {
	var fresh []int
	for p := range files {
		r := progressRow{SessionID: session, Position: p, DoneAt: &at}
		res, err := tx.NewInsert().Model(&r).On("CONFLICT (session_id, position) DO UPDATE").
			Set("done_at = EXCLUDED.done_at").Where("dp.done_at IS NULL").Exec(ctx)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			fresh = append(fresh, p)
		}
	}
	return fresh, nil
}

// count counts session id's download of its share, once, from ip; the share ends in the same step at its limit.
// Whether this call counted it.
func count(ctx context.Context, tx bun.Tx, id, ip string, at time.Time) (bool, error) {
	var shareID string
	err := tx.NewUpdate().Model((*sessionDLRow)(nil)).Set("counted_at = ?", at).Where("id = ? AND counted_at IS NULL", id).
		Returning("share_id").Scan(ctx, &shareID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // counted before
	}
	if err != nil {
		return false, err
	}
	var r shareRow
	if err := tx.NewUpdate().Model(&r).Set("downloads = downloads + 1").Where("id = ?", shareID).
		Returning("file_id, downloads, max_downloads").Scan(ctx); err != nil {
		return false, err
	}
	if err := event(ctx, tx, domain.Event{Kind: domain.EventDownload, ShareID: shareID, FileID: r.FileID, IP: ip, At: at}); err != nil {
		return false, err
	}
	if r.MaxDownloads == nil || r.Downloads < *r.MaxDownloads {
		return true, nil
	}
	return true, end(ctx, tx, func(q *bun.UpdateQuery) *bun.UpdateQuery { return q.Where("id = ?", shareID) }, domain.EndLimit, at)
}
