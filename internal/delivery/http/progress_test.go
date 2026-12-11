package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
)

// stall is a response that waits at its first body write until resume closes, as a slow recipient's download does.
type stall struct {
	*httptest.ResponseRecorder
	started, resume chan struct{}
	once            sync.Once
}

func (w *stall) Write(p []byte) (int, error) {
	w.once.Do(func() {
		close(w.started)
		<-w.resume
	})
	return w.ResponseRecorder.Write(p)
}

// A recipient still downloading half an hour after the share ended at its limit: the status counts the share until
// the download ends, so the control panel doesn't stop the app under it; her session counts as it finishes. The recap
// keeps the time it was sending.
func TestLongDownloadKeepsTheAppUp(t *testing.T) {
	a := newAPI(t)
	f := putFile(t, a, "film.mp4", "0123456789")
	one := 1
	sh := newShare(t, a, f.ID, func(n *shares.New) { n.MaxDownloads = &one })
	d := "/d/" + sh.ID
	ana, bob := newRecipient(a, "198.51.100.7"), newRecipient(a, "203.0.113.5")
	ana.unlock(sh.ID, "")
	bob.unlock(sh.ID, "")

	u, _ := url.Parse("https://get.example.com" + d + "/file")
	r := httptest.NewRequest("GET", u.String(), nil)
	r.RemoteAddr = ana.ip + ":4242"
	for _, c := range ana.jar.Cookies(u) {
		r.AddCookie(c)
	}
	w := &stall{ResponseRecorder: httptest.NewRecorder(), started: make(chan struct{}), resume: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		env(a).pub.ServeHTTP(w, r)
	}()
	<-w.started

	if w := bob.get(d+"/file", ""); w.Code != http.StatusOK {
		t.Fatalf("bob: %d", w.Code)
	}
	if got := getShare(t, a, sh.ID); got.EndReason != domain.EndLimit {
		t.Fatalf("bob's download didn't end the share: %+v", got)
	}
	env(a).clock.add(30 * time.Minute)
	st, err := env(a).sh.Status(context.Background())
	if err != nil || st.ActiveShares != 1 || st.Downloading != 1 || st.Shares != 0 {
		t.Fatalf("while ana downloads: %+v %v", st, err)
	}
	if got := env(a).sh.Serving(); got[sh.ID] != 1 {
		t.Errorf("serving: %v", got)
	}

	close(w.resume)
	<-done
	if w.Code != http.StatusOK || w.Body.String() != "0123456789" {
		t.Fatalf("ana's download: %d %q", w.Code, w.Body)
	}
	if st, _ := env(a).sh.Status(context.Background()); st.ActiveShares != 0 || st.Downloading != 0 {
		t.Errorf("once it ended: %+v", st)
	}
	if v := byID(listShares(t, a, member(t, a, "ana@b.c", "Ana"), "all"), sh.ID); v.File.Downloads != 2 || v.Files[0].Downloads != 2 ||
		v.Recap.Visits != 2 || v.Recap.SendingMs != 30*60*1000 || v.Recap.Speed != 0 {
		t.Errorf("the API's recap: %+v", v)
	}
	got := getShare(t, a, sh.ID)
	if got.Sending != 30*time.Minute || got.BytesSent != 20 || got.Visits != 2 || got.FileDownloads[0] != 2 || got.Downloads != 2 {
		t.Errorf("recap: sending %v, bytes %d, visits %d, file %v, share %d", got.Sending, got.BytesSent, got.Visits, got.FileDownloads, got.Downloads)
	}
}
