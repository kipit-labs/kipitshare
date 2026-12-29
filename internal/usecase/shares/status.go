package shares

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

const (
	// quiet is how long after its last download an ended share still counts as active: a resume may follow.
	quiet = 15 * time.Minute
	// eventsPage is how many events a page of the activity log holds.
	eventsPage = 50
)

// Status is what the app is doing, for the header and for whoever scales it down.
type Status struct {
	// ActiveShares counts the active shares, the ended ones downloaded from in the last quarter of an hour, and those
	// sending a file now: zero means nobody needs the app now.
	ActiveShares int `json:"activeShares"`
	// Downloading counts the requests sending a file now.
	Downloading int `json:"downloading"`
	// Shares counts the shares active now, as the Shares page lists them: what the header shows.
	Shares       int   `json:"shares"`
	Files        int   `json:"files"` // on the volume
	Bytes        int64 `json:"bytes"`
	LockedShares int   `json:"lockedShares"`
	Free         int64 `json:"free"` // what an upload may take
}

// Status is the app's status now.
func (s *Service) Status(ctx context.Context) (Status, error) {
	now := s.clock.Now()
	var st Status
	var err error
	serving := s.serving.perShare()
	ids := make([]string, 0, len(serving))
	for id, n := range serving {
		ids = append(ids, id)
		st.Downloading += n
	}
	// A download running for longer than quiet still counts: its share is serving.
	if st.ActiveShares, err = s.repo.ActiveShares(ctx, now, now.Add(-quiet), ids); err != nil {
		return st, err
	}
	files, err := s.lib.List(ctx)
	if err != nil {
		return st, err
	}
	for _, f := range files {
		if f.MissingAt == nil {
			st.Files++
			st.Bytes += f.Size
		}
	}
	list, err := s.repo.ListShares(ctx)
	if err != nil {
		return st, err
	}
	for _, sh := range list {
		switch sh.State(now) {
		case domain.StateActive:
			st.Shares++
		case domain.StateLocked:
			st.LockedShares++
		}
	}
	st.Free, err = s.lib.Room()
	return st, err
}

// Activity is a page of the activity log, newest first: the events before event id before, or the newest for "".
func (s *Service) Activity(ctx context.Context, before string) ([]domain.Event, error) {
	return s.repo.ListEvents(ctx, before, eventsPage)
}

// Sending is whether a file is being sent now.
func (s *Service) Sending() bool { return len(s.serving.perShare()) > 0 }

// Serving is how many requests send each share's files now, by share id.
func (s *Service) Serving() map[string]int { return s.serving.perShare() }
