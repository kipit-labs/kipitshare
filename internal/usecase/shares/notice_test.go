package shares

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// oneShare is a store of one share, whose sessions count their download or not.
type oneShare struct {
	domain.ShareRepository
	sh     domain.Share
	counts bool
	err    error
}

func (r *oneShare) GetShare(context.Context, string) (domain.Share, error) { return r.sh, r.err }
func (r *oneShare) Sent(context.Context, domain.Sent) (bool, error)        { return r.counts, nil }

// oneUser is a store of one account.
type oneUser struct {
	domain.UserRepository
	u   domain.User
	err error
}

func (r *oneUser) GetUser(_ context.Context, id string) (domain.User, error) {
	if id != r.u.ID {
		return domain.User{}, domain.ErrNotFound
	}
	return r.u, r.err
}

type mail struct{ to, subject, body string }

// post is a mail server: it hands each email to send.
type post struct {
	send func(ctx context.Context, m mail) error
}

func (p post) Send(ctx context.Context, to, subject, body string) error {
	return p.send(ctx, mail{to, subject, body})
}

const noticeIP = "198.51.100.7"

// noticing is a service whose one share, Ana's, asks for notices, emailed through send, and its log.
func noticing(send func(context.Context, mail) error) (*Service, *oneShare, *oneUser, *bytes.Buffer) {
	repo := &oneShare{counts: true, sh: domain.Share{ID: "secretlinksecretlink22", CreatedBy: "ana", Password: "hunter2", PasswordHash: "h",
		NotifyOnDownload: true, File: domain.File{Path: "films/holiday.mp4"}}}
	users := &oneUser{u: domain.User{Account: accounts.Account{ID: "ana", Email: "ana@b.c", Name: "Ana"}}}
	var logs bytes.Buffer
	s := NewService(repo, users, nil, nil, nil, fixed(t0), slog.New(slog.NewTextHandler(&logs, nil)), "https://get.b.c", "https://share.b.c", post{send})
	return s, repo, users, &logs
}

// finish has a session of the share send its last bytes.
func finish(t *testing.T, s *Service, repo *oneShare) {
	t.Helper()
	d := &Download{Share: repo.sh, release: func(time.Time) time.Duration { return 0 }}
	if counted, err := s.Sent(context.Background(), d, noticeIP, 0, 10, 10); err != nil || counted != repo.counts {
		t.Fatalf("sent: %v %v", counted, err)
	}
}

// The notice goes to the share's creator in their language, names the share, and holds nothing a stranger could use.
func TestNotice(t *testing.T) {
	for lang, want := range map[string][2]string{
		"":   {"“holiday.mp4” was downloaded", "finished downloading “holiday.mp4”"},
		"fr": {"« holiday.mp4 » a été téléchargé", "fini de télécharger « holiday.mp4 »"},
	} {
		var got []mail
		s, repo, users, logs := noticing(func(_ context.Context, m mail) error { got = append(got, m); return nil })
		users.u.Language = lang
		finish(t, s, repo)
		s.Wait()
		if len(got) != 1 || got[0].to != "ana@b.c" || got[0].subject != want[0] || !strings.Contains(got[0].body, want[1]) ||
			!strings.Contains(got[0].body, "\nhttps://share.b.c/shares\n") {
			t.Fatalf("%q: %+v %s", lang, got, logs)
		}
		for _, secret := range []string{repo.sh.ID, repo.sh.Password, "get.b.c", noticeIP} {
			if strings.Contains(got[0].subject+got[0].body, secret) {
				t.Errorf("%q: the notice tells %s: %+v", lang, secret, got[0])
			}
		}
	}
}

// No notice: for a response that didn't count the download, a share that doesn't ask for it (now, whatever it asked
// when the download began), or a creator gone, banned or without an email.
func TestNoNotice(t *testing.T) {
	now := t0
	for name, set := range map[string]func(*Service, *oneShare, *oneUser){
		"not counted":       func(_ *Service, r *oneShare, _ *oneUser) { r.counts = false },
		"off":               func(_ *Service, r *oneShare, _ *oneUser) { r.sh.NotifyOnDownload = false },
		"creator deleted":   func(_ *Service, r *oneShare, _ *oneUser) { r.sh.CreatedBy = "" },
		"banned":            func(_ *Service, _ *oneShare, u *oneUser) { u.u.BannedAt = &now },
		"banned at kipitid": func(_ *Service, _ *oneShare, u *oneUser) { u.u.KipitidBanned = true },
		"no email":          func(_ *Service, _ *oneShare, u *oneUser) { u.u.Email = "" },
		"no mail server":    func(s *Service, _ *oneShare, _ *oneUser) { s.mailer = nil },
	} {
		s, repo, users, logs := noticing(func(_ context.Context, m mail) error { t.Errorf("%s: sent %+v", name, m); return nil })
		set(s, repo, users)
		finish(t, s, repo)
		s.Wait()
		if logs.Len() > 0 {
			t.Errorf("%s: logged %s", name, logs)
		}
	}
}

// What goes wrong with a notice is logged, never the download's failure.
func TestNoticeFails(t *testing.T) {
	for name, set := range map[string]func(*oneShare, *oneUser){
		"smtp down": func(*oneShare, *oneUser) {},
		"no share":  func(r *oneShare, _ *oneUser) { r.err = errors.New("disk") },
		"no user":   func(_ *oneShare, u *oneUser) { u.err = errors.New("disk") },
	} {
		s, repo, users, logs := noticing(func(context.Context, mail) error { return errors.New("smtp down") })
		set(repo, users)
		finish(t, s, repo)
		s.Wait()
		if !strings.Contains(logs.String(), "download notice") {
			t.Errorf("%s: log %q", name, logs)
		}
	}
}

// A mail server that hangs holds no download, piles up no more than the queue, and is given up on at shutdown.
func TestNoticeHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tried := 0
		s, repo, _, logs := noticing(func(ctx context.Context, _ mail) error { tried++; <-ctx.Done(); return ctx.Err() })
		start := time.Now()
		for i := range noticeQueue + 3 {
			repo.sh.ID = fmt.Sprint("share", i) // each under its own cap
			finish(t, s, repo)
			synctest.Wait()
		}
		if d := time.Since(start); d != 0 {
			t.Errorf("the downloads waited %v", d)
		}
		if n := strings.Count(logs.String(), "download notice"); n != 2 || tried != 1 {
			t.Errorf("%d dropped past the queue, %d under way, want 2 and 1", n, tried)
		}
		s.Wait()
		if d := time.Since(start); d != noticeGrace {
			t.Errorf("shutdown took %v", d)
		}
	})
}

// Someone downloads one share again and again while the mail server is slow: its creator gets noticeCap emails a day, the
// downloads all count, the log says it once, and another share's notice still goes out.
func TestNoticeFlood(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow, got := make(chan struct{}), map[string]int{}
		s, repo, _, logs := noticing(func(_ context.Context, m mail) error { <-slow; got[m.subject]++; return nil })
		s.clock = domain.SystemClock{}
		flood := func(id string, n int) {
			t.Helper()
			repo.sh.ID, repo.sh.DisplayName = id, id
			for range n {
				finish(t, s, repo)
			}
			synctest.Wait()
		}
		flood("loud", 3*noticeQueue)
		flood("quiet", 1)
		close(slow)
		synctest.Wait()
		if loud, quiet := got["“loud” was downloaded"], got["“quiet” was downloaded"]; loud != noticeCap || quiet != 1 {
			t.Errorf("%d emails of the flooded share, %d of the other, want %d and 1", loud, quiet, noticeCap)
		}
		if n := strings.Count(logs.String(), "\n"); n != 1 || !strings.Contains(logs.String(), "share=loud") {
			t.Errorf("%d log lines, want one on the flooded share: %.300s", n, logs)
		}
		time.Sleep(noticeDay)
		flood("loud", 1)
		if n := got["“loud” was downloaded"]; n != noticeCap+1 {
			t.Errorf("a day later: %d emails, want one more", n)
		}
		s.Wait()
	})
}
