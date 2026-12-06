//go:build memory

package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"
)

// The memory budgets of docs/design.md, measured on this process (`make bench-memory`, Linux only): the app as
// wire() builds it, and the test's own client next to it, so the numbers are an upper bound.
const (
	idleRSS      = 25 << 20
	transferRSS  = 40 << 20
	transferHeap = 8 << 20
	big          = 10 << 30
)

// proc reads a field of /proc/self/status, in bytes.
func proc(t *testing.T, field string) int64 {
	t.Helper()
	f, err := os.Open("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), field+":"); ok {
			var kb int64
			fmt.Sscan(v, &kb)
			return kb << 10
		}
	}
	t.Fatalf("no %s", field)
	return 0
}

// peak runs fn and gives the process's peak RSS and the heap's while it ran.
func peak(t *testing.T, fn func()) (rss, heap uint64) {
	t.Helper()
	runtime.GC()
	debug.FreeOSMemory()
	if err := os.WriteFile("/proc/self/clear_refs", []byte("5"), 0); err != nil { // resets VmHWM
		t.Fatal(err)
	}
	var mu sync.Mutex
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			mu.Lock()
			heap = max(heap, m.HeapInuse)
			mu.Unlock()
			select {
			case <-done:
				return
			case <-tick.C:
			}
		}
	}()
	fn()
	close(done)
	<-stopped
	return uint64(proc(t, "VmHWM")), heap
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestMemoryBudgets(t *testing.T) {
	app := newTestApp(t)
	secret := newToken(t, app.setUp(t), "bench").Secret
	bot := app.bot(t, secret)
	libraryOf(t, app.dir, 999)
	f, err := os.Create(filepath.Join(app.dir, "library", "big.bin"))
	if err != nil || f.Truncate(big) != nil || f.Close() != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := app.scan(t.Context()); err != nil {
			t.Fatal(err)
		}
		app.clock.add(time.Minute)
	}
	lib := bot.library()
	if len(lib) != 1000 {
		t.Fatalf("%d files", len(lib))
	}

	runtime.GC()
	debug.FreeOSMemory()
	rss := proc(t, "VmRSS")
	t.Logf("idle, 1000 files: RSS %.1f MiB (budget 25)", float64(rss)/(1<<20))
	if rss > idleRSS {
		t.Errorf("idle RSS %d over budget", rss)
	}

	var sh share
	want(t, "share", bot.do("POST", "/api/v1/shares", map[string]any{"fileId": lib["big.bin"].ID, "expiresIn": 86400}, &sh),
		http.StatusCreated)
	tlsSrv := httptest.NewTLSServer(app.public)
	t.Cleanup(tlsSrv.Close)
	for _, l := range []struct {
		name string
		url  string
		tr   http.RoundTripper
	}{
		{"download", app.publicURL, http.DefaultTransport},
		{"download over TLS", tlsSrv.URL, &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}},
	} {
		jar, _ := cookiejar.New(nil)
		c := &http.Client{Jar: jar, Transport: l.tr}
		d := l.url + "/d/" + sh.ID
		r, err := c.Post(d+"/unlock", "application/json", nil)
		if err != nil || r.StatusCode != http.StatusNoContent {
			t.Fatalf("unlock %v %v", r, err)
		}
		r.Body.Close()
		measure(t, l.name, func() int64 {
			r, err := c.Get(d + "/file")
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			n, _ := io.Copy(io.Discard, r.Body)
			return n
		})
	}

	measure(t, "upload", func() int64 {
		req, _ := http.NewRequestWithContext(context.Background(), "POST", app.url+"/api/v1/files?name=up.bin",
			io.LimitReader(zeros{}, big))
		req.ContentLength = big
		req.Header.Set("Authorization", "Bearer "+secret)
		r, err := http.DefaultClient.Do(req)
		if err != nil || r.StatusCode != http.StatusCreated {
			t.Fatalf("upload %v %v", r, err)
		}
		r.Body.Close()
		return big
	})
}

// measure runs a 10 GB transfer and checks it held to the budgets.
func measure(t *testing.T, name string, transfer func() int64) {
	t.Helper()
	var n int64
	start := time.Now()
	rss, heap := peak(t, func() { n = transfer() })
	t.Logf("%s, 10 GiB in %v: peak RSS %.1f MiB (budget 40), peak heap %.1f MiB (budget 8)", name,
		time.Since(start).Round(time.Millisecond), float64(rss)/(1<<20), float64(heap)/(1<<20))
	if n != big || rss > transferRSS || heap > transferHeap {
		t.Errorf("%s: %d bytes, RSS %d, heap %d", name, n, rss, heap)
	}
}
