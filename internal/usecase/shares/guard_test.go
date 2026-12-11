package shares

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

var t0 = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

func TestLimiter(t *testing.T) {
	l := newLimiter(5, time.Minute)
	for i := range 5 {
		if w := l.wait("ip", t0.Add(time.Duration(i)*time.Second)); w != 0 {
			t.Fatalf("failure %d waits %v", i, w)
		}
		l.add("ip", t0.Add(time.Duration(i)*time.Second))
	}
	if w := l.wait("ip", t0.Add(10*time.Second)); w != 50*time.Second {
		t.Errorf("after 5: wait %v, want until the first is a minute old", w)
	}
	if w := l.wait("other", t0); w != 0 {
		t.Errorf("another key waits %v", w)
	}
	if w := l.wait("ip", t0.Add(time.Minute)); w != 0 {
		t.Errorf("a minute later: wait %v", w)
	}
	// Stale keys go once there are many.
	for i := range maxKeys {
		l.add(string(rune(i)), t0)
	}
	l.add("new", t0.Add(2*time.Minute))
	if len(l.hits) != 1 {
		t.Errorf("%d keys kept, want the new one alone", len(l.hits))
	}
}

// One hash runs, 8 wait, the next is busy; a canceled wait gives up.
func TestGate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g, hold := newGate(8), make(chan struct{})
		errs := make(chan error, 9)
		for range 9 {
			go func() { errs <- g.do(context.Background(), func() { <-hold }) }()
		}
		synctest.Wait()
		if err := g.do(context.Background(), func() {}); !errors.Is(err, ErrBusy) {
			t.Fatalf("the tenth: %v", err)
		}
		close(hold)
		for range 9 {
			if err := <-errs; err != nil {
				t.Fatal(err)
			}
		}
		g.run <- struct{}{} // one running
		ctx, cancel := context.WithCancel(context.Background())
		go func() { errs <- g.do(ctx, func() { t.Error("ran") }) }()
		synctest.Wait()
		cancel()
		if err := <-errs; !errors.Is(err, context.Canceled) {
			t.Errorf("canceled: %v", err)
		}
	})
}

func TestSlots(t *testing.T) {
	s := newSlots(2, 3)
	r1, _ := s.take("a", "A", t0)
	if _, ok := s.take("a", "A", t0); !ok {
		t.Fatal("second of a")
	}
	if _, ok := s.take("a", "A", t0); ok {
		t.Error("third of a")
	}
	if _, ok := s.take("b", "A", t0); !ok {
		t.Fatal("first of b")
	}
	if got := s.perShare(); len(got) != 1 || got["A"] != 3 {
		t.Errorf("per share: %v", got)
	}
	if _, ok := s.take("c", "C", t0); ok {
		t.Error("past the total")
	}
	if d := r1(t0.Add(time.Minute)); d != 0 {
		t.Errorf("a's other request still runs, yet %v", d)
	}
	r1(t0) // twice is once
	if _, ok := s.take("c", "C", t0); !ok {
		t.Error("after a release")
	}
	if _, ok := s.take("c", "C", t0); ok {
		t.Error("released twice")
	}
}

// A session's sending time runs from its first request to the end of its last, overlaps counted once.
func TestSlotsSending(t *testing.T) {
	s := newSlots(4, 8)
	r1, _ := s.take("a", "A", t0)
	r2, _ := s.take("a", "A", t0.Add(time.Second))
	if d := r1(t0.Add(5 * time.Second)); d != 0 {
		t.Errorf("first ends while the second runs: %v", d)
	}
	if d := r2(t0.Add(9 * time.Second)); d != 9*time.Second {
		t.Errorf("last ends: %v", d)
	}
	if got := s.perShare(); len(got) != 0 {
		t.Errorf("nothing runs: %v", got)
	}
	r3, _ := s.take("a", "A", t0.Add(time.Minute))
	if d := r3(t0.Add(time.Minute + 2*time.Second)); d != 2*time.Second {
		t.Errorf("a later request: %v", d)
	}
	if d := r3(t0.Add(time.Hour)); d != 0 {
		t.Errorf("released twice: %v", d)
	}
}

func TestNewShareRules(t *testing.T) {
	day, zero, year := int64(86400), 0, t0.Add(maxLife+time.Second)
	in := func(n int64) *int64 { return &n }
	at := func(t time.Time) *time.Time { return &t }
	for name, tc := range map[string]struct {
		n     New
		field string
	}{
		"no end":        {New{}, "expiresAt"},
		"both ends":     {New{ExpiresIn: &day, ExpiresAt: at(t0.Add(time.Hour))}, "expiresAt"},
		"past":          {New{ExpiresAt: at(t0)}, "expiresAt"},
		"past a year":   {New{ExpiresAt: &year}, "expiresAt"},
		"zero life":     {New{ExpiresIn: in(0)}, "expiresIn"},
		"life too long": {New{ExpiresIn: in(366 * day)}, "expiresIn"},
		"no download":   {New{ExpiresIn: &day, MaxDownloads: &zero}, "maxDownloads"},
		"long password": {New{ExpiresIn: &day, Password: string(make([]byte, 257))}, "password"},
		"control name":  {New{ExpiresIn: &day, DisplayName: "a\nb"}, "displayName"},
		"long name":     {New{ExpiresIn: &day, DisplayName: strings.Repeat("é", 128)}, "displayName"},
	} {
		s := &Service{clock: fixed(t0)}
		_, err := s.Create(context.Background(), "u", tc.n)
		var e *domain.Error
		if !errors.As(err, &e) || e.Code != "invalid_share" || e.Params["field"] != tc.field {
			t.Errorf("%s: %v, want invalid %s", name, err, tc.field)
		}
	}
	if end, err := ends(New{ExpiresIn: &day}, t0); err != nil || !end.Equal(t0.Add(24*time.Hour)) {
		t.Errorf("a day: %v %v", end, err)
	}
	if end, err := ends(New{ExpiresAt: at(t0.Add(maxLife).In(time.FixedZone("x", 3600)))}, t0); err != nil || end.Location() != time.UTC {
		t.Errorf("a year, in another zone: %v %v", end, err)
	}
}

type fixed time.Time

func (f fixed) Now() time.Time { return time.Time(f) }
