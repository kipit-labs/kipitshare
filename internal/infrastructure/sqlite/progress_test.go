package sqlite

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// sendAll records a response sending the whole first file (10 bytes) of share to session, from one IP.
func sendAll(ctx context.Context, s *Store, session, share string, at time.Time) (bool, error) {
	return s.Sent(ctx, domain.Sent{SessionID: session, ShareID: share, IP: "198.51.100.7", At: at, Size: 10, Files: 1, End: 10, Bytes: 10})
}

// A download manager's chunks, the last one first: the download counts once the session holds every byte, and only
// then; a chunk sent again counts its bytes, not another download.
func TestSentParts(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	f := addFile(t, s, "F")
	one := 1
	addShare(t, s, domain.Share{ID: "sh", FileID: f.ID, MaxDownloads: &one})
	dlSession(t, s, "S", "sh", t0.Add(time.Hour))
	part := func(start, end int64, at time.Time, sending time.Duration) bool {
		t.Helper()
		counted, err := s.Sent(ctx, domain.Sent{SessionID: "S", ShareID: "sh", IP: "198.51.100.7", At: at, Size: 10, Files: 1,
			Start: start, End: end, Bytes: end - start, Sending: sending})
		if err != nil {
			t.Fatal(err)
		}
		return counted
	}
	if part(7, 10, t0, 0) || part(0, 4, t0, 0) {
		t.Fatal("counted before the session holds the whole file")
	}
	if sh, _ := s.GetShare(ctx, "sh"); sh.Downloads != 0 || sh.FileDownloads[0] != 0 || sh.State(t0) != domain.StateActive {
		t.Fatalf("parts: %+v", sh)
	}
	if !part(3, 8, t0.Add(time.Minute), 90*time.Second) {
		t.Fatal("the missing part didn't count")
	}
	if part(0, 10, t0.Add(2*time.Minute), 0) {
		t.Error("the whole file again counted")
	}
	sh, _ := s.GetShare(ctx, "sh")
	if sh.Downloads != 1 || !slices.Equal(sh.FileDownloads, []int{1}) || sh.EndReason != domain.EndLimit {
		t.Errorf("whole: %+v", sh)
	}
	if sh.Visits != 1 || sh.BytesSent != 22 || sh.Sending != 90*time.Second || !sh.LastSentAt.Equal(t0.Add(2*time.Minute)) {
		t.Errorf("recap: visits %d, bytes %d, sending %v, last %v", sh.Visits, sh.BytesSent, sh.Sending, sh.LastSentAt)
	}

	// Nothing of the file (a HEAD, an error): the time and bytes count, no part of the file.
	if part(4, 4, t0.Add(3*time.Minute), time.Second) {
		t.Error("an empty part counted")
	}
	if sh, _ := s.GetShare(ctx, "sh"); sh.Sending != 91*time.Second || !sh.LastSentAt.Equal(t0.Add(2*time.Minute)) {
		t.Errorf("an empty part: %v %v", sh.Sending, sh.LastSentAt)
	}
	if _, err := sendAll(ctx, s, "S", "nope", t0); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("an unknown share: %v", err)
	}
}

// A share of several files: each file counts its own downloads, the archive counts each of them once, and the share's
// download counts the first time a session holds a whole file or the archive. The library adds up each file's.
func TestSentSeveral(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := addFile(t, s, "A"), addFile(t, s, "B")
	addShare(t, s, domain.Share{ID: "both", FileID: a.ID, Files: []domain.File{a, b}})
	addShare(t, s, domain.Share{ID: "b", FileID: b.ID})
	for _, id := range []string{"S1", "S2", "S3"} {
		dlSession(t, s, id, "both", t0.Add(time.Hour))
	}
	dlSession(t, s, "T", "b", t0.Add(time.Hour))
	send := func(session, share string, pos int, size int64) bool {
		t.Helper()
		counted, err := s.Sent(ctx, domain.Sent{SessionID: session, ShareID: share, At: t0, Position: pos, Size: size, Files: 2, End: size, Bytes: size})
		if err != nil {
			t.Fatal(err)
		}
		return counted
	}
	if !send("S1", "both", domain.Archive, 30) {
		t.Fatal("the archive didn't count")
	}
	if send("S1", "both", 1, 10) || send("S1", "both", domain.Archive, 30) {
		t.Error("a file the archive brought counted again")
	}
	if !send("S2", "both", 1, 10) || send("S2", "both", 0, 10) {
		t.Error("a second session: its first whole file counts the share, its second doesn't")
	}
	if !send("S3", "both", 0, 10) || !send("T", "b", 0, 10) {
		t.Error("third session, other share")
	}
	sh, _ := s.GetShare(ctx, "both")
	if sh.Downloads != 3 || !slices.Equal(sh.FileDownloads, []int{3, 2}) || sh.Visits != 3 {
		t.Errorf("several: %d downloads, files %v, visits %d", sh.Downloads, sh.FileDownloads, sh.Visits)
	}
	files, _ := s.ListFiles(ctx)
	for _, f := range files {
		if want := map[string]int{"A": 3, "B": 3}[f.ID]; f.Downloads != want {
			t.Errorf("%s downloaded %d times, want %d", f.ID, f.Downloads, want)
		}
	}

	// Forgetting the sessions forgets their progress, not the counts.
	if err := s.Forget(ctx, t0.Add(2*time.Hour), t0); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.NewRaw("SELECT count(*) FROM download_progress").Scan(ctx, &left); err != nil || left != 0 {
		t.Errorf("progress left: %d %v", left, err)
	}
	if sh, _ := s.GetShare(ctx, "both"); !slices.Equal(sh.FileDownloads, []int{3, 2}) {
		t.Errorf("counts after forgetting: %v", sh.FileDownloads)
	}
}

// A share made before the counts per file: one of a single file keeps its downloads; the sessions kept are visits.
func TestDownloadCountsBackfill(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "k.db")
	before := fstest.MapFS{}
	entries, _ := fs.ReadDir(migrations, "migrations")
	for _, e := range entries {
		if e.Name() < "00007" {
			b, _ := fs.ReadFile(migrations, "migrations/"+e.Name())
			before[e.Name()] = &fstest.MapFile{Data: b}
		}
	}
	db, err := openDB(ctx, path, before)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"INSERT INTO files (id, path, size, mtime, origin, created_at) VALUES ('F', 'a.mp4', 3, '2026-12-05', 'drop', '2026-12-05')",
		"INSERT INTO files (id, path, size, mtime, origin, created_at) VALUES ('G', 'b.mp4', 3, '2026-12-05', 'drop', '2026-12-05')",
		"INSERT INTO shares (id, file_id, downloads, expires_at, delete_file_on_end, created_at) VALUES ('one', 'F', 2, '2027-01-01', 0, '2026-12-05')",
		"INSERT INTO shares (id, file_id, downloads, expires_at, delete_file_on_end, created_at) VALUES ('two', 'F', 1, '2027-01-01', 0, '2026-12-05')",
		"INSERT INTO share_files (share_id, file_id, position) VALUES ('one', 'F', 0), ('two', 'F', 0), ('two', 'G', 1)",
		"INSERT INTO download_sessions (id, token_hash, share_id, ip, created_at, expires_at, last_used_at) VALUES " +
			"('d1', 'h1', 'two', '', '2026-12-05', '2027-01-01', '2026-12-05'), ('d2', 'h2', 'two', '', '2026-12-05', '2027-01-01', '2026-12-05')",
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	one, _ := s.GetShare(ctx, "one")
	two, _ := s.GetShare(ctx, "two")
	if !slices.Equal(one.FileDownloads, []int{2}) || one.Visits != 2 || !slices.Equal(two.FileDownloads, []int{0, 0}) || two.Visits != 2 {
		t.Errorf("backfilled: one %v %d, two %v %d", one.FileDownloads, one.Visits, two.FileDownloads, two.Visits)
	}
}
