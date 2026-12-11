package http

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
)

// Unknown, ended, locked and missing shares answer the same on every public route, byte for byte, even with the right
// password or a session opened before; without a session, the file is a redirect to the page whatever the share.
func TestOne404(t *testing.T) {
	a := newAPI(t)
	ctx, w := context.Background(), env(a)
	f, gone := putFile(t, a, "a.txt", "aaaa"), putFile(t, a, "b.txt", "bbbb")
	pw := func(n *shares.New) { n.Password = "pw" }
	revoked, expired, locked, missing := newShare(t, a, f.ID, pw), newShare(t, a, f.ID, func(n *shares.New) {
		hour := int64(3600)
		n.ExpiresIn, n.Password = &hour, "pw"
	}), newShare(t, a, f.ID, pw), newShare(t, a, gone.ID, pw)
	one := 1
	limit := newShare(t, a, f.ID, func(n *shares.New) { n.Password, n.MaxDownloads = "pw", &one })

	in := map[string]*recipient{}
	for _, sh := range []domain.Share{revoked, expired, locked, missing, limit} {
		in[sh.ID] = newRecipient(a, "198.51.100.1")
		in[sh.ID].unlock(sh.ID, "pw")
	}
	in[limit.ID].get("/d/"+limit.ID+"/file", "")
	if err := w.sh.Revoke(ctx, revoked.ID); err != nil {
		t.Fatal(err)
	}
	for i := range domain.LockAfter {
		if _, err := w.st.FailPassword(ctx, locked.ID, fmt.Sprint(i), w.clock.Now()); err != nil {
			t.Fatal(err)
		}
	}
	at := w.clock.Now()
	if err := w.st.SetMissing(ctx, gone.ID, &at); err != nil {
		t.Fatal(err)
	}
	w.clock.add(time.Hour)

	type route struct{ method, path, body string }
	routes := func(id string) []route {
		return []route{{"GET", "/d/" + id, ""}, {"GET", "/d/" + id + "/info", ""}, {"POST", "/d/" + id + "/unlock", `{"password":"pw"}`}}
	}
	stranger := newRecipient(a, "203.0.113.9")
	var want []*httptest.ResponseRecorder
	for _, r := range routes("q9Xc2LmA0vT7hKpR3sWbYe") {
		want = append(want, stranger.do(r.method, r.path, r.body, nil))
	}
	ip := 10 // each try from its own IP: the IP limit has its own test
	for name, sh := range map[string]domain.Share{"revoked": revoked, "expired": expired, "locked": locked, "missing": missing,
		"ended by its limit": limit} {
		for i, r := range routes(sh.ID) {
			ip++
			got := newRecipient(a, fmt.Sprintf("203.0.113.%d", ip)).do(r.method, r.path, r.body, nil)
			if got.Code != http.StatusNotFound || got.Code != want[i].Code || !bytes.Equal(got.Body.Bytes(), want[i].Body.Bytes()) {
				t.Errorf("%s: %s %s: %d %q, want %d %q", name, r.method, r.path, got.Code, got.Body, want[i].Code, want[i].Body)
			}
		}
		if got := stranger.get("/d/"+sh.ID+"/file", ""); got.Code != http.StatusSeeOther {
			t.Errorf("%s: the file without a session: %d", name, got.Code)
		}
		if sh.ID == limit.ID {
			continue // its session may finish
		}
		if got := in[sh.ID].get("/d/"+sh.ID+"/file", ""); got.Code != http.StatusNotFound || !bytes.Equal(got.Body.Bytes(), want[1].Body.Bytes()) {
			t.Errorf("%s: the file with a session: %d %q", name, got.Code, got.Body)
		}
	}
}

// Wrong passwords: 5 a minute per IP across shares, checked before the share is looked up; 5 a minute per share; the
// 20th locks the share, which then refuses the right password too.
func TestWrongPasswords(t *testing.T) {
	a := newAPI(t)
	clock := env(a).clock
	f := putFile(t, a, "a.txt", "aaaa")
	pw := func(n *shares.New) { n.Password = "right" }
	one, two := newShare(t, a, f.ID, pw), newShare(t, a, f.ID, pw)

	eve := newRecipient(a, "198.51.100.66")
	for _, id := range []string{one.ID, one.ID, two.ID, "q9Xc2LmA0vT7hKpR3sWbYe", two.ID} {
		if w := eve.unlock(id, "wrong"); w.Code != http.StatusUnauthorized && w.Code != http.StatusNotFound {
			t.Fatalf("try on %s: %d %s", id, w.Code, w.Body)
		}
	}
	for _, id := range []string{one.ID, "q9Xc2LmA0vT7hKpR3sWbYe"} {
		w := eve.unlock(id, "right")
		if w.Code != http.StatusTooManyRequests || code(t, w) != "rate_limited" || w.Header().Get("Retry-After") != "60" ||
			!bytes.Contains(w.Body.Bytes(), []byte(`"retry_after":60`)) {
			t.Errorf("the 6th from the IP, on %s: %d %s %v", id, w.Code, w.Body, w.Header())
		}
	}
	// The same /64 is the same client.
	if w := newRecipient(a, "2001:db8::1").unlock(two.ID, "wrong"); w.Code != http.StatusUnauthorized {
		t.Fatal(w.Code)
	}
	for i := range 4 {
		newRecipient(a, fmt.Sprintf("2001:db8::%x", i+2)).unlock("q9Xc2LmA0vT7hKpR3sWbYe", "")
	}
	if w := newRecipient(a, "2001:db8::ff").unlock(two.ID, "right"); w.Code != http.StatusTooManyRequests {
		t.Errorf("another address of the /64: %d", w.Code)
	}

	// Per share: another IP on two, which had 3 failures this minute.
	if w := newRecipient(a, "203.0.113.1").unlock(two.ID, "wrong"); w.Code != http.StatusUnauthorized {
		t.Fatalf("4th on two: %d", w.Code)
	}
	if w := newRecipient(a, "203.0.113.2").unlock(two.ID, "wrong"); w.Code != http.StatusUnauthorized {
		t.Fatalf("5th on two: %d", w.Code)
	}
	if w := newRecipient(a, "203.0.113.3").unlock(two.ID, "right"); w.Code != http.StatusTooManyRequests {
		t.Errorf("6th on two from a fresh IP: %d", w.Code)
	}
	clock.add(time.Minute)
	if w := eve.unlock(one.ID, "right"); w.Code != http.StatusNoContent {
		t.Errorf("a minute later: %d %s", w.Code, w.Body)
	}

	// Locking: 20 failures in all, from many IPs over minutes. A right password doesn't reset the count.
	failed := getShare(t, a, two.ID).FailedAttempts
	for i := failed; i < domain.LockAfter; i++ {
		if i%5 == 0 {
			clock.add(time.Minute)
		}
		if w := newRecipient(a, fmt.Sprintf("192.0.2.%d", i)).unlock(two.ID, "wrong"); w.Code != http.StatusUnauthorized {
			t.Fatalf("failure %d: %d %s", i+1, w.Code, w.Body)
		}
	}
	clock.add(time.Minute)
	if w := newRecipient(a, "192.0.2.200").unlock(two.ID, "right"); w.Code != http.StatusNotFound {
		t.Errorf("locked: %d", w.Code)
	}
	list, _ := env(a).st.ListEvents(context.Background(), "", 100)
	if list[0].Kind != domain.EventLocked || list[0].ShareID != two.ID {
		t.Errorf("last event: %+v", list[0])
	}
}

// rfWriter is a ResponseWriter whose ReadFrom notes what it was given, as net/http's does to use sendfile.
type rfWriter struct {
	*httptest.ResponseRecorder
	src io.Reader
}

func (w *rfWriter) ReadFrom(r io.Reader) (int64, error) {
	w.src = r
	return io.Copy(w.ResponseRecorder, r)
}

// The counter hands ServeContent's file to the ResponseWriter's ReadFrom: net/http then sends it with sendfile.
func TestCounterKeepsReaderFrom(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	for rng, want := range map[string][2]int64{"": {0, 10}, "bytes=6-": {6, 10}, "bytes=0-5": {0, 6}} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		rw := &rfWriter{ResponseRecorder: httptest.NewRecorder()}
		c := &counter{ResponseWriter: rw}
		r := httptest.NewRequest("GET", "/", nil)
		if rng != "" {
			r.Header.Set("Range", rng)
		}
		http.ServeContent(c, r, "", time.Time{}, f)
		_ = f.Close()
		lr, ok := rw.src.(*io.LimitedReader)
		if !ok {
			t.Fatalf("%q: ReadFrom got %T", rng, rw.src)
		}
		if _, ok := lr.R.(*os.File); !ok {
			t.Errorf("%q: the reader under the limit is %T, not the file", rng, lr.R)
		}
		if start, end := c.span("GET"); [2]int64{start, end} != want {
			t.Errorf("%q: span %d-%d, want %v", rng, start, end, want)
		}
		if start, end := c.span("HEAD"); end != start {
			t.Errorf("%q: a HEAD sent %d-%d", rng, start, end)
		}
	}
	if c := (&counter{ResponseWriter: httptest.NewRecorder()}); c.Unwrap() == nil {
		t.Error("no Unwrap for http.ResponseController")
	}
}

// heapSink is a ResponseWriter that throws the body away, sampling the heap every 64 MiB.
type heapSink struct {
	header http.Header
	n      int64
	peak   uint64
}

func (s *heapSink) Header() http.Header { return s.header }
func (s *heapSink) WriteHeader(int)     {}
func (s *heapSink) Write(p []byte) (int, error) {
	before := s.n
	s.n += int64(len(p))
	if before>>26 != s.n>>26 {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		s.peak = max(s.peak, m.HeapAlloc)
	}
	return len(p), nil
}

// TestDownloadHeap sends a sparse 1 GB file to a recipient: the heap stays within the design's 8 MiB, and it counts.
func TestDownloadHeap(t *testing.T) {
	a := newAPI(t)
	w := env(a)
	const size = 1 << 30
	p := filepath.Join(w.dir, "library", "big.bin")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(p, size); err != nil {
		t.Fatal(err)
	}
	f := domain.File{ID: "01JDZ0000000000000000000BB", Path: "big.bin", Size: size, MTime: w.clock.Now(), Origin: domain.OriginDrop,
		CreatedAt: w.clock.Now()}
	if err := w.st.AddFile(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	sh := newShare(t, a, f.ID, func(*shares.New) {})
	tok := newRecipient(a, "198.51.100.7").unlock(sh.ID, "").Result().Cookies()[0].Value

	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	base := m.HeapAlloc
	r := httptest.NewRequest("GET", "/d/"+sh.ID+"/file", nil)
	r.AddCookie(&http.Cookie{Name: downloadCookie, Value: tok})
	sink := &heapSink{header: http.Header{}}
	w.pub.ServeHTTP(sink, r)
	if sink.n != size || sink.peak == 0 {
		t.Fatalf("sent %d bytes, heap sampled %d", sink.n, sink.peak)
	}
	if grew := int64(sink.peak) - int64(base); grew > 8<<20 {
		t.Errorf("heap grew %d bytes sending 1 GB", grew)
	}
	if n := getShare(t, a, sh.ID).Downloads; n != 1 {
		t.Errorf("downloads: %d", n)
	}
}

// A session serves 16 requests at once, past which busy tells the client to come back; a file gone from the disk
// before the scan sees it is the 404; a body that isn't JSON, or a password past 256 bytes, is refused.
func TestFileLimits(t *testing.T) {
	a := newAPI(t)
	w := env(a)
	ctx := context.Background()
	f := putFile(t, a, "a.txt", "aaaa")
	sh := newShare(t, a, f.ID, func(n *shares.New) { n.Password = "pw" })
	rc := newRecipient(a, "198.51.100.7")
	tok := rc.unlock(sh.ID, "pw").Result().Cookies()[0].Value
	var held []*shares.Download
	for range 16 {
		d, err := w.sh.Open(ctx, sh.ID, shares.All, tok)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, d)
	}
	if r := rc.get("/d/"+sh.ID+"/file", ""); r.Code != http.StatusServiceUnavailable || code(t, r) != "busy" || r.Header().Get("Retry-After") != "1" {
		t.Errorf("the 17th: %d %s %v", r.Code, r.Body, r.Header())
	}
	for _, d := range held {
		_ = d.Close()
	}
	if r := rc.get("/d/"+sh.ID+"/file", ""); r.Code != http.StatusOK {
		t.Errorf("once released: %d", r.Code)
	}

	if err := os.Remove(filepath.Join(w.dir, "library", "a.txt")); err != nil {
		t.Fatal(err)
	}
	if r := rc.get("/d/"+sh.ID+"/file", ""); r.Code != http.StatusNotFound {
		t.Errorf("gone from the disk: %d", r.Code)
	}

	other := newRecipient(a, "198.51.100.8")
	if r := other.do("POST", "/d/"+sh.ID+"/unlock", "{", nil); r.Code != http.StatusBadRequest {
		t.Errorf("not JSON: %d", r.Code)
	}
	if r := other.unlock(sh.ID, strings.Repeat("p", 257)); r.Code != http.StatusUnauthorized {
		t.Errorf("a long password: %d", r.Code)
	}
}

// A file the scan found missing can't be shared; the sweeper stops when the database fails, and its loop when the
// app does.
func TestSharesAndFailures(t *testing.T) {
	a := newAPI(t)
	w := env(a)
	ctx := context.Background()
	f := putFile(t, a, "a.txt", "aaaa")
	at := w.clock.Now()
	if err := w.st.SetMissing(ctx, f.ID, &at); err != nil {
		t.Fatal(err)
	}
	day := int64(86400)
	var e *domain.Error
	if _, err := w.sh.Create(ctx, "", shares.New{FileID: f.ID, ExpiresIn: &day}); !errors.As(err, &e) || e.Params["field"] != "fileId" {
		t.Errorf("sharing a missing file: %v", err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	w.sh.Run(stopped, time.Minute) // returns at once
	_ = w.st.Close()
	if err := w.sh.Sweep(ctx); err == nil {
		t.Error("a sweep on a closed database")
	}
}
