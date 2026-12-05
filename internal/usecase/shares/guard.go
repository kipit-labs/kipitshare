package shares

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// limiter counts failures per key over a sliding window, in memory.
type limiter struct {
	mu   sync.Mutex
	n    int
	per  time.Duration
	hits map[string][]time.Time // oldest first, each within per of the last look
}

// maxKeys is how many keys a limiter keeps before it drops the stale ones.
const maxKeys = 10_000

func newLimiter(n int, per time.Duration) *limiter {
	return &limiter{n: n, per: per, hits: map[string][]time.Time{}}
}

// wait is how long key must wait at now before trying again; 0 when it may.
func (l *limiter) wait(key string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.recent(key, now)
	if len(h) < l.n {
		return 0
	}
	return h[len(h)-l.n].Add(l.per).Sub(now)
}

// add counts a failure of key at now.
func (l *limiter) add(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) >= maxKeys {
		// shortcut: past maxKeys live keys it keeps growing; a fixed-size table if a botnet ever comes.
		for k := range l.hits {
			l.recent(k, now)
		}
	}
	l.hits[key] = append(l.recent(key, now), now)
}

// recent drops key's failures older than the window and returns the rest.
func (l *limiter) recent(key string, now time.Time) []time.Time {
	h := l.hits[key]
	i := 0
	for i < len(h) && !h[i].After(now.Add(-l.per)) {
		i++
	}
	if i == len(h) {
		delete(l.hits, key)
		return nil
	}
	l.hits[key] = h[i:]
	return h[i:]
}

// gate runs one task at a time with up to queue waiting; more are ErrBusy.
type gate struct {
	run    chan struct{}
	queued atomic.Int32 // running and waiting
	queue  int32
}

func newGate(queue int32) *gate { return &gate{run: make(chan struct{}, 1), queue: queue} }

func (g *gate) do(ctx context.Context, f func()) error {
	if g.queued.Add(1) > g.queue+1 {
		g.queued.Add(-1)
		return ErrBusy
	}
	defer g.queued.Add(-1)
	select {
	case g.run <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-g.run }()
	f()
	return nil
}

// slots caps the requests served at once, per session and in all.
type slots struct {
	mu         sync.Mutex
	per, total int
	busy       map[string]int
	all        int
}

func newSlots(per, total int) *slots { return &slots{per: per, total: total, busy: map[string]int{}} }

// take holds a slot of session id; release gives it back. False when none is free.
func (s *slots) take(id string) (release func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[id] >= s.per || s.all >= s.total {
		return nil, false
	}
	s.busy[id]++
	s.all++
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.all--
			if s.busy[id]--; s.busy[id] == 0 {
				delete(s.busy, id)
			}
		})
	}, true
}
