package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

var t0 = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

func addFile(t *testing.T, s *Store, id string) domain.File {
	t.Helper()
	f := domain.File{ID: id, Path: id + ".mp4", Size: 10, MTime: t0, Origin: domain.OriginUpload, CreatedAt: t0}
	if err := s.AddFile(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	return f
}

func addShare(t *testing.T, s *Store, sh domain.Share) domain.Share {
	t.Helper()
	if sh.ExpiresAt.IsZero() {
		sh.ExpiresAt = t0.Add(24 * time.Hour)
	}
	sh.CreatedAt = t0
	if err := s.AddShare(context.Background(), sh); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetShare(context.Background(), sh.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func kinds(t *testing.T, s *Store) []string {
	t.Helper()
	list, err := s.ListEvents(context.Background(), "", 100)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range slices.Backward(list) {
		k := string(e.Kind)
		if e.Detail != "" && e.Kind == domain.EventEnded {
			k += ":" + e.Detail
		}
		out = append(out, k)
	}
	return out
}

func dlSession(t *testing.T, s *Store, id, share string, expires time.Time) {
	t.Helper()
	err := s.AddDownloadSession(context.Background(), domain.DownloadSession{ID: id, TokenHash: "h" + id, ShareID: share, IP: "198.51.100.7",
		CreatedAt: t0, ExpiresAt: expires, LastUsedAt: t0})
	if err != nil {
		t.Fatal(err)
	}
}

func TestShares(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	f := addFile(t, s, "01F")
	two := 2
	sh := addShare(t, s, domain.Share{ID: "abc", FileID: f.ID, DisplayName: "Trip", PasswordHash: "$argon2id$x", MaxDownloads: &two, DeleteFileOnEnd: true})
	if sh.File.Path != "01F.mp4" || sh.Name() != "Trip" || *sh.DownloadsLeft() != 2 || sh.State(t0) != domain.StateActive || sh.CreatedBy != "" {
		t.Fatalf("share: %+v", sh)
	}
	if _, err := s.GetShare(ctx, "nope"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("unknown share: %v", err)
	}

	// A session's download counts once, however many times it is asked; the second session's reaches the limit and
	// ends the share in the same step.
	dlSession(t, s, "S1", "abc", t0.Add(time.Hour))
	dlSession(t, s, "S2", "abc", t0.Add(time.Hour))
	if got, err := s.DownloadSession(ctx, "abc", "hS1", t0); err != nil || got.ID != "S1" || got.CountedAt != nil {
		t.Fatalf("session: %+v %v", got, err)
	}
	for _, miss := range [][3]any{{"other", "hS1", t0}, {"abc", "hX", t0}, {"abc", "hS1", t0.Add(time.Hour)}} {
		if _, err := s.DownloadSession(ctx, miss[0].(string), miss[1].(string), miss[2].(time.Time)); !domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("session %v: %v", miss, err)
		}
	}
	if err := s.TouchDownloadSession(ctx, "S1", t0.Add(time.Minute), t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.DownloadSession(ctx, "abc", "hS1", t0.Add(90*time.Minute)); got.ID != "S1" {
		t.Errorf("a touched session isn't extended: %+v", got)
	}
	for i, want := range []bool{true, false, false} {
		if counted, err := sendAll(ctx, s, "S1", "abc", t0); err != nil || counted != want {
			t.Fatalf("count %d: %v %v", i, counted, err)
		}
	}
	if sh, _ = s.GetShare(ctx, "abc"); sh.Downloads != 1 || sh.EndedAt != nil {
		t.Fatalf("after one: %+v", sh)
	}
	if counted, _ := sendAll(ctx, s, "S2", "abc", t0.Add(time.Minute)); !counted {
		t.Fatal("second session not counted")
	}
	if sh, _ = s.GetShare(ctx, "abc"); sh.Downloads != 2 || sh.EndedAt == nil || sh.EndReason != domain.EndLimit || sh.State(t0) != domain.StateEnded {
		t.Fatalf("at the limit: %+v", sh)
	}

	// Wrong passwords count, and lock the share at the 20th.
	g := addShare(t, s, domain.Share{ID: "guess", FileID: f.ID, PasswordHash: "h", Password: "pw"})
	if g.Password != "pw" {
		t.Errorf("password kept: %q", g.Password)
	}
	for i := 1; i <= domain.LockAfter+1; i++ {
		locked, err := s.FailPassword(ctx, g.ID, "203.0.113.9", t0)
		if err != nil || locked != (i >= domain.LockAfter) {
			t.Fatalf("fail %d: %v %v", i, locked, err)
		}
	}
	if g, _ = s.GetShare(ctx, "guess"); g.FailedAttempts != domain.LockAfter+1 || g.State(t0) != domain.StateLocked {
		t.Errorf("locked: %+v", g)
	}
	if _, err := s.FailPassword(ctx, "nope", "", t0); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("unknown share's password: %v", err)
	}

	// Revoking ends a share once; again is nothing; an unknown one isn't found.
	if err := s.EndShare(ctx, "guess", domain.EndRevoked, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.EndShare(ctx, "guess", domain.EndRevoked, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if g, _ = s.GetShare(ctx, "guess"); g.EndReason != domain.EndRevoked || !g.EndedAt.Equal(t0) || g.Password != "" || g.PasswordHash != "h" {
		t.Errorf("revoked: %+v", g)
	}
	if err := s.EndShare(ctx, "nope", domain.EndRevoked, t0); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("revoking an unknown share: %v", err)
	}

	list, err := s.ListShares(ctx)
	if err != nil || len(list) != 2 || list[0].File.ID != f.ID {
		t.Errorf("list: %+v %v", list, err)
	}
	want := []string{"upload", "download", "download", "ended:limit"}
	for range domain.LockAfter + 1 {
		want = append(want, "wrong_password")
	}
	want = slices.Insert(want, 4+domain.LockAfter, "locked")
	want = append(want, "ended:revoked")
	if got := kinds(t, s); !slices.Equal(got, want) {
		t.Errorf("events:\n got %v\nwant %v", got, want)
	}
	if page, _ := s.ListEvents(ctx, "", 2); len(page) != 2 {
		t.Errorf("a page of 2: %v", page)
	} else if older, _ := s.ListEvents(ctx, page[1].ID, 100); len(older) != len(want)-2 {
		t.Errorf("older than the page: %d", len(older))
	}
}

// Expired shares end at their own end date; a file is deleted only once no share of it is on, no session of it is
// live, and the share that ended last asked for it; deleting a file ends its shares.
func TestEndingAndDeleting(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	for _, id := range []string{"KEEP", "GO", "BUSY", "LAST", "DEL"} {
		addFile(t, s, id)
	}
	day := t0.Add(24 * time.Hour)
	addShare(t, s, domain.Share{ID: "keep", FileID: "KEEP", ExpiresAt: day})                        // didn't ask
	addShare(t, s, domain.Share{ID: "go", FileID: "GO", ExpiresAt: day, DeleteFileOnEnd: true})     // asked
	addShare(t, s, domain.Share{ID: "busy", FileID: "BUSY", ExpiresAt: day, DeleteFileOnEnd: true}) // asked, a session open
	dlSession(t, s, "B", "busy", day.Add(time.Hour))
	addShare(t, s, domain.Share{ID: "last1", FileID: "LAST", ExpiresAt: day, DeleteFileOnEnd: true})
	addShare(t, s, domain.Share{ID: "last2", FileID: "LAST", ExpiresAt: day.Add(time.Hour)}) // ends last, didn't ask
	addShare(t, s, domain.Share{ID: "del", FileID: "DEL", ExpiresAt: day.Add(48 * time.Hour)})

	files, err := s.ListFiles(ctx)
	if err != nil || len(files) != 5 {
		t.Fatalf("files: %v %v", files, err)
	}
	for _, f := range files {
		if want := map[string]int{"LAST": 2}[f.ID]; f.Shares != max(want, 1) {
			t.Errorf("%s has %d shares", f.ID, f.Shares)
		}
	}
	if n, _ := s.ActiveShares(ctx, t0, t0, nil); n != 6 {
		t.Errorf("active at the start: %d", n)
	}
	if files, _ := s.FilesToDelete(ctx, t0); len(files) != 0 {
		t.Errorf("deleting while shares are on: %v", files)
	}
	after := day.Add(time.Minute)
	if err := s.EndExpired(ctx, after); err != nil {
		t.Fatal(err)
	}
	if sh, _ := s.GetShare(ctx, "go"); sh.EndReason != domain.EndExpired || !sh.EndedAt.Equal(day) {
		t.Errorf("expired: %+v", sh)
	}
	if sh, _ := s.GetShare(ctx, "last2"); sh.EndedAt != nil {
		t.Errorf("a share ended before its date: %+v", sh)
	}
	ids := func(now time.Time) []string {
		files, err := s.FilesToDelete(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, f := range files {
			out = append(out, f.ID)
		}
		slices.Sort(out)
		return out
	}
	if got := ids(after); !slices.Equal(got, []string{"GO"}) {
		t.Errorf("to delete after a day: %v", got)
	}
	later := day.Add(2 * time.Hour)
	if err := s.EndExpired(ctx, later); err != nil {
		t.Fatal(err)
	}
	if got := ids(later); !slices.Equal(got, []string{"BUSY", "GO"}) {
		t.Errorf("to delete once the session expired: %v (LAST's last share didn't ask)", got)
	}
	// The status counts the shares on, and an ended one a session used lately.
	if err := s.TouchDownloadSession(ctx, "B", later, later.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.ActiveShares(ctx, later, later.Add(-15*time.Minute), nil); n != 2 {
		t.Errorf("active later: %d, want del and busy", n)
	}
	// And one sending a file now, however long ago its request began.
	if n, _ := s.ActiveShares(ctx, later, later.Add(-15*time.Minute), []string{"go", "busy"}); n != 3 {
		t.Errorf("active with go sending: %d, want del, busy and go", n)
	}

	if err := s.DeleteFile(ctx, "DEL", later); err != nil {
		t.Fatal(err)
	}
	if sh, _ := s.GetShare(ctx, "del"); sh.EndReason != domain.EndFileDeleted || sh.File.ID != "DEL" {
		t.Errorf("a deleted file's share: %+v", sh)
	}
	gone := later.Add(time.Minute)
	if err := s.SetMissing(ctx, "KEEP", &gone); err != nil {
		t.Fatal(err)
	}
	got := kinds(t, s)
	for _, k := range []string{"ended:expired", "ended:file_deleted", "delete", "missing"} {
		if !slices.Contains(got, k) {
			t.Errorf("no %s event in %v", k, got)
		}
	}

	if err := s.Forget(ctx, later.Add(2*time.Hour), gone); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DownloadSession(ctx, "busy", "hB", t0); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("an old session stays: %v", err)
	}
	if left, _ := s.ListEvents(ctx, "", 100); len(left) != 1 || left[0].Kind != domain.EventMissing {
		t.Errorf("events left: %+v", left)
	}
}

// Every change fails whole when the database does: nothing half written, the error returned.
func TestSharesStoreFailures(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	addFile(t, s, "F")
	addShare(t, s, domain.Share{ID: "sh", FileID: "F"})
	_ = s.Close()
	for name, err := range map[string]error{
		"add":       s.AddShare(ctx, domain.Share{ID: "x", FileID: "F", ExpiresAt: t0, CreatedAt: t0}),
		"end":       s.EndShare(ctx, "sh", domain.EndRevoked, t0),
		"expire":    s.EndExpired(ctx, t0),
		"session":   s.AddDownloadSession(ctx, domain.DownloadSession{ID: "d", ShareID: "sh"}),
		"touch":     s.TouchDownloadSession(ctx, "d", t0, t0),
		"forget":    s.Forget(ctx, t0, t0),
		"delete":    s.DeleteFile(ctx, "F", t0),
		"missing":   s.SetMissing(ctx, "F", &t0),
		"addFile":   s.AddFile(ctx, domain.File{ID: "G", Path: "g", CreatedAt: t0}),
		"listFiles": func() error { _, err := s.ListFiles(ctx); return err }(),
		"list":      func() error { _, err := s.ListShares(ctx); return err }(),
		"fail":      func() error { _, err := s.FailPassword(ctx, "sh", "", t0); return err }(),
		"sent":      func() error { _, err := sendAll(ctx, s, "d", "sh", t0); return err }(),
		"toDelete":  func() error { _, err := s.FilesToDelete(ctx, t0); return err }(),
		"active":    func() error { _, err := s.ActiveShares(ctx, t0, t0, nil); return err }(),
		"events":    func() error { _, err := s.ListEvents(ctx, "", 1); return err }(),
		"get":       func() error { _, err := s.DownloadSession(ctx, "sh", "h", t0); return err }(),
	} {
		if err == nil || domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("%s on a closed database: %v", name, err)
		}
	}
}

func TestSeveralFiles(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b, c := addFile(t, s, "A"), addFile(t, s, "B"), addFile(t, s, "C")
	day := t0.Add(24 * time.Hour)
	sh := addShare(t, s, domain.Share{ID: "both", FileID: b.ID, Files: []domain.File{b, a}, ExpiresAt: day, DeleteFileOnEnd: true})
	if len(sh.Files) != 2 || sh.Files[0].ID != "B" || sh.Files[1].ID != "A" || sh.File.ID != "B" || sh.Size() != 20 {
		t.Fatalf("files in order: %+v", sh.Files)
	}
	addShare(t, s, domain.Share{ID: "c", FileID: c.ID, ExpiresAt: day})
	files, _ := s.ListFiles(ctx)
	for _, f := range files {
		if want := map[string]int{"A": 1, "B": 1, "C": 1}[f.ID]; f.Shares != want {
			t.Errorf("%s counts %d shares, want %d", f.ID, f.Shares, want)
		}
	}

	// One of its files gone from the volume: the whole share is missing, and not active for the control panel.
	if err := s.SetMissing(ctx, "A", &t0); err != nil {
		t.Fatal(err)
	}
	if sh, _ := s.GetShare(ctx, "both"); sh.State(t0) != domain.StateMissing {
		t.Errorf("a file missing: %s", sh.State(t0))
	}
	if n, _ := s.ActiveShares(ctx, t0, t0, nil); n != 1 {
		t.Errorf("active with a file missing: %d", n)
	}
	if err := s.SetMissing(ctx, "A", nil); err != nil {
		t.Fatal(err)
	}

	// Ended with "delete": every file of it goes, none of another share's.
	if err := s.EndShare(ctx, "both", domain.EndRevoked, t0); err != nil {
		t.Fatal(err)
	}
	gone, _ := s.FilesToDelete(ctx, t0)
	var got []string
	for _, f := range gone {
		got = append(got, f.ID)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("files to delete: %v", got)
	}

	// Deleting the second file of a share ends it.
	d := addFile(t, s, "D")
	addShare(t, s, domain.Share{ID: "cd", FileID: c.ID, Files: []domain.File{c, d}, ExpiresAt: day})
	if err := s.DeleteFile(ctx, "D", t0); err != nil {
		t.Fatal(err)
	}
	if sh, _ := s.GetShare(ctx, "cd"); sh.Reason(t0) != domain.EndFileDeleted {
		t.Errorf("second file deleted: %+v", sh)
	}
}
