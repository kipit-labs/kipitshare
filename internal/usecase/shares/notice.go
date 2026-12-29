package shares

import (
	"context"
	"fmt"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

const (
	// noticeQueue is how many notices wait for the one being sent.
	// shortcut: past it (a mail server that hangs) a notice is logged and dropped; a table of them if that ever matters.
	noticeQueue = 100
	// noticeCap is the most notices of one share in noticeDay: anyone with the link of an unlimited share can download it
	// again and again. Half the queue, so one share always leaves room for the others'.
	noticeCap = 50
	noticeDay = 24 * time.Hour
	// noticeGrace is how long a shutdown waits for the notices under way.
	noticeGrace = 30 * time.Second
)

// notices are the emails telling a share's creator of a finished download, by language: the subject takes the share's
// name, the body the name and the Shares page.
var notices = map[string]struct{ subject, body string }{
	"en": {"“%s” was downloaded", `Someone finished downloading “%s”.

Your shares and their downloads:

%s

You asked for this email when making or editing the share. Edit it to stop them.
`},
	"fr": {"« %s » a été téléchargé", `Quelqu'un a fini de télécharger « %s ».

Vos partages et leurs téléchargements :

%s

Vous avez demandé cet e-mail en créant ou en modifiant le partage. Modifiez-le pour ne plus en recevoir.
`},
}

// mayNotify is whether user may turn on the notices of a share by creator: their own only, on a server with mail.
func (s *Service) mayNotify(user, creator string) bool { return s.mailer != nil && user == creator }

// notify emails share id's creator that a download of it finished, if they asked for it: in the background, one at a
// time, tried once (a server may fail after taking an email: trying again could send it twice).
func (s *Service) notify(id string) {
	if s.mailer == nil {
		return
	}
	s.noticing.Go(func() {
		if err := s.sendNotice(s.noticeCtx, id); err != nil {
			s.log.Warn("download notice not sent", "share", id, "err", err)
		}
	})
}

// sendNotice reads the share as it is now: it may have changed since the download began.
func (s *Service) sendNotice(ctx context.Context, id string) error {
	sh, err := s.repo.GetShare(ctx, id)
	if err != nil || !sh.NotifyOnDownload || sh.CreatedBy == "" {
		return err
	}
	u, err := s.users.GetUser(ctx, sh.CreatedBy)
	switch {
	case domain.IsKind(err, domain.ErrNotFound):
		return nil
	case err != nil || u.Email == "" || u.BannedAt != nil || u.KipitidBanned:
		return err
	}
	if now := s.clock.Now(); !s.noticed.take(id, now) {
		if s.capLogged.take(id, now) {
			s.log.Warn("download notices capped: more of this share are dropped", "share", id, "cap", noticeCap, "per", noticeDay)
		}
		return nil
	}
	n, ok := notices[u.Language]
	if !ok {
		n = notices["en"]
	}
	var sent error
	if err := s.mailing.do(ctx, func() {
		sent = s.mailer.Send(ctx, u.Email, fmt.Sprintf(n.subject, sh.Name()), fmt.Sprintf(n.body, sh.Name(), s.appURL+"/shares"))
	}); err != nil {
		return err
	}
	return sent
}

// Wait returns once the notices under way are sent, or given up on after noticeGrace, for a clean shutdown.
func (s *Service) Wait() {
	defer time.AfterFunc(noticeGrace, s.stopNotices).Stop()
	s.noticing.Wait()
}
