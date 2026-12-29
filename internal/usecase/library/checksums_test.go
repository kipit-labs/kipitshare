package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

func zeros(n int) string {
	h := sha256.Sum256(make([]byte, n))
	return hex.EncodeToString(h[:])
}

func sum(t *testing.T, s *Service, path string) string {
	t.Helper()
	list, err := s.List(ctx())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range list {
		if f.Path == path {
			return f.SHA256
		}
	}
	t.Fatalf("no %s", path)
	return ""
}

func scan(t *testing.T, s *Service) {
	t.Helper()
	if err := s.Scan(ctx()); err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
}

// hashing runs s's checksums until the test ends.
func hashing(t *testing.T, s *Service, sending func() bool) {
	t.Helper()
	c, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	go s.RunChecksums(c, sending)
}

func idleDisk() bool { return false }

func old(id, path string, c *fakeClock) domain.File {
	return domain.File{ID: id, Path: path, Origin: domain.OriginDrop, CreatedAt: c.Now()}
}

// A file has its checksum after a scan, once: files there before too. One changed on the volume loses it at once, and
// gets the new one after it held still for 10 s.
func TestChecksumFollowsTheFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r, v, c := newService(t)
		v.put("a.mkv", 3, c.Now().Add(-time.Hour))
		r.files = []domain.File{old("1", "a.mkv", c)}
		hashing(t, s, idleDisk)
		if got := sum(t, s, "a.mkv"); got != "" {
			t.Fatalf("before any scan: %q", got)
		}
		scan(t, s)
		time.Sleep(time.Second)
		if got := sum(t, s, "a.mkv"); got != zeros(3) {
			t.Fatalf("checksum %q", got)
		}
		scan(t, s)
		time.Sleep(time.Second)
		if len(v.opened) != 1 {
			t.Errorf("read again unchanged: %v", v.opened)
		}

		v.put("a.mkv", 4, c.Now())
		if got := sum(t, s, "a.mkv"); got != "" {
			t.Errorf("changed, still the old one: %q", got)
		}
		scan(t, s)
		time.Sleep(time.Second)
		if len(v.opened) != 1 {
			t.Error("read while it may still be written")
		}
		c.add(settle)
		scan(t, s)
		time.Sleep(time.Second)
		if got := sum(t, s, "a.mkv"); got != zeros(4) {
			t.Errorf("after the change: %q", got)
		}
		_ = v.Remove("a.mkv")
		if got := sum(t, s, "a.mkv"); got != "" {
			t.Errorf("gone, still a checksum: %q", got)
		}
	})
}

// A file that changes while it is read gets no checksum from that read; the next scan starts it again.
func TestChecksumOfAFileChangingMeanwhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r, v, c := newService(t)
		v.put("a.mkv", 3, c.Now().Add(-time.Hour))
		r.files = []domain.File{old("1", "a.mkv", c)}
		v.reading = func() { v.put("a.mkv", 5, c.Now().Add(-time.Minute)) }
		hashing(t, s, idleDisk)
		scan(t, s)
		time.Sleep(time.Second)
		if f, _ := r.GetFile(ctx(), "1"); f.SHA256 != "" {
			t.Fatalf("kept %+v", f)
		}
		scan(t, s)
		time.Sleep(time.Second)
		if got := sum(t, s, "a.mkv"); got != zeros(5) {
			t.Errorf("checksum %q", got)
		}
	})
}

// While a file is sent or received, hashing waits between chunks; alone it doesn't. A new file goes before the rest of
// a long backlog. A stop mid-file keeps nothing of it, and the next run starts it again.
func TestChecksumsGiveWay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r, v, c := newService(t)
		at := c.Now().Add(-time.Hour)
		for _, p := range []string{"a", "b", "new"} {
			v.put(p, 4*hashChunk, at)
		}
		r.files = []domain.File{old("1", "a", c), old("2", "b", c)}
		busy := true
		run, stop := context.WithCancel(t.Context())
		go s.RunChecksums(run, func() bool { return busy })
		start := time.Now()
		scan(t, s)
		time.Sleep(hashPause / 2)
		r.files = append([]domain.File{old("3", "new", c)}, r.files...)
		scan(t, s)
		time.Sleep(4 * hashPause)
		if sum(t, s, "a") == "" || time.Since(start) < 4*hashPause {
			t.Error("a not hashed at the slow pace")
		}
		if sum(t, s, "new") != "" {
			t.Error("new hashed at full speed under a transfer")
		}
		stop()
		synctest.Wait()

		busy = false
		s.writing.Store("upload", true) // an upload slows it as well
		hashing(t, s, func() bool { return busy })
		scan(t, s)
		time.Sleep(hashPause)
		if sum(t, s, "new") != "" {
			t.Error("new hashed at full speed under an upload")
		}
		s.writing.Delete("upload")
		time.Sleep(2 * hashPause)
		if sum(t, s, "new") != zeros(4*hashChunk) || sum(t, s, "b") == "" {
			t.Error("not all hashed once nothing moves")
		}
		if !slices.Equal(v.opened, []string{"a", "new", "new", "b"}) {
			t.Errorf("order %v", v.opened)
		}
	})
}

// A file that can't be read is tried once per version, not every scan, and doesn't hold back the others.
func TestChecksumOfAnUnreadableFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newClock()
		b := &broken{fakeRepo: &fakeRepo{}, vol: newVol(), at: "Open"}
		b.vol.put("a", 1, c.Now().Add(-time.Hour))
		b.files = []domain.File{old("1", "a", c)}
		s := NewService(b, brokenVol{b}, c, discard())
		hashing(t, s, idleDisk)
		scan(t, s)
		time.Sleep(time.Second)
		b.at = ""
		scan(t, s)
		time.Sleep(time.Second)
		if len(b.vol.opened) != 0 {
			t.Error("tried again unchanged")
		}
		b.vol.put("a", 2, c.Now().Add(-time.Minute))
		scan(t, s)
		time.Sleep(time.Second)
		if got := sum(t, s, "a"); got != zeros(2) {
			t.Errorf("changed since: %q", got)
		}
	})
}
