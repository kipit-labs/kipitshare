package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// The activity log names each event's share and file as they are now, newest first, a page at a time.
func TestListEventsNames(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	f := addFile(t, s, "F1")
	addShare(t, s, domain.Share{ID: "named", FileID: f.ID, DisplayName: "For Léa"})
	addShare(t, s, domain.Share{ID: "plain", FileID: f.ID})
	for _, id := range []string{"named", "plain"} {
		if err := s.EndShare(ctx, id, domain.EndRevoked, t0.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.ListEvents(ctx, "", 1)
	if err != nil || len(list) != 1 {
		t.Fatalf("first page: %+v, %v", list, err)
	}
	if e := list[0]; e.ShareID != "plain" || e.ShareName != "F1.mp4" || e.FilePath != "F1.mp4" {
		t.Errorf("newest: %+v", e)
	}
	list, err = s.ListEvents(ctx, list[0].ID, 10)
	if err != nil || len(list) == 0 || list[0].ShareName != "For Léa" {
		t.Errorf("next page: %+v, %v", list, err)
	}
}
