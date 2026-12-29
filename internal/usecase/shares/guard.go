package shares

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// limiter counts failures, or notices, per key over a sliding window, in memory.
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
	l.record(key, now)
}

// take counts one of key at now unless it has its n already; whether it did.
func (l *limiter) take(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.recent(key, now)) >= l.n {
		return false
	}
	l.record(key, now)
	return true
}

func (l *limiter) record(key string, now time.Time) {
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

// slots caps the requests served at once, per session and in all, and keeps how long each session has been sending.
type slots struct {
	mu         sync.Mutex
	per, total int
	busy       map[string]*sending // by session
	all        int
}

// sending is a session's requests under way: how many, for which share, since when one runs.
type sending struct {
	n     int
	share string
	since time.Time
}

func newSlots(per, total int) *slots {
	return &slots{per: per, total: total, busy: map[string]*sending{}}
}

// take holds a slot of session id, of share, at now; release gives it back at its now and returns how long the session
// was sending when this was its last request running, 0 otherwise or when called again. False when no slot is free.
func (s *slots) take(id, share string, now time.Time) (release func(time.Time) time.Duration, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.busy[id]
	if b != nil && b.n >= s.per || s.all >= s.total {
		return nil, false
	}
	if b == nil {
		b = &sending{share: share, since: now}
		s.busy[id] = b
	}
	b.n++
	s.all++
	var once sync.Once
	return func(now time.Time) (d time.Duration) {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.all--
			if b.n--; b.n == 0 {
				delete(s.busy, id)
				d = max(now.Sub(b.since), 0)
			}
		})
		return d
	}, true
}

// perShare is how many requests send each share's files now, by share.
func (s *slots) perShare() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int, len(s.busy))
	for _, b := range s.busy {
		out[b.share] += b.n
	}
	return out
}
