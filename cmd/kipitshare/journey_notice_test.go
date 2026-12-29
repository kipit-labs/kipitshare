package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts/smtp/smtptest"

	"github.com/kipit-labs/kipitshare/internal/config"
)

// The admin asks for an email at each finished download. Ana's download, cut short, resumed out of order and fetched
// again, sends one; Bob's another; the share next to it, which doesn't ask, none.
func TestJourneyDownloadNotice(t *testing.T) {
	srv := smtptest.NewServer(t)
	app := newTestAppWith(t, func(c *config.Config) {
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "kipitshare <share@kipitshare.test>"
	})
	adm := app.setUp(t)
	want(t, "upload", adm.raw("POST", "/api/v1/files?name=film.mkv", strings.NewReader("0123456789"), nil), http.StatusCreated)
	body := map[string]any{"fileId": adm.library()["film.mkv"].ID, "expiresIn": 3600, "displayName": "Été à la mer", "password": "hunter2"}
	var quiet, sh share
	want(t, "share without notices", adm.do("POST", "/api/v1/shares", body, &quiet), http.StatusCreated)
	body["notifyOnDownload"] = true
	want(t, "share", adm.do("POST", "/api/v1/shares", body, &sh), http.StatusCreated)

	unlock := func(id string) *client {
		c := app.recipient(t)
		want(t, "unlock", c.raw("POST", "/d/"+id+"/unlock", strings.NewReader(`{"password":"hunter2"}`), nil), http.StatusNoContent)
		return c
	}
	file := "/d/" + sh.ID + "/file"
	want(t, "the quiet share", unlock(quiet.ID).raw("GET", "/d/"+quiet.ID+"/file", nil, nil), http.StatusOK)
	ana := unlock(sh.ID)
	for _, r := range []string{"bytes=6-9", "bytes=0-2", "bytes=0-2"} {
		want(t, r, ana.raw("GET", file, nil, map[string]string{"Range": r}), http.StatusPartialContent)
	}
	if n := len(srv.Messages); n != 0 {
		t.Fatalf("%d emails before the download is whole", n)
	}
	want(t, "the missing part", ana.raw("GET", file, nil, map[string]string{"Range": "bytes=3-5"}), http.StatusPartialContent)
	to, _, text := text(t, <-srv.Messages)
	if to != "<admin@kipitshare.test>" || !strings.Contains(text, "“Été à la mer”") || !strings.Contains(text, "http://kipitshare.test/shares") {
		t.Fatalf("the notice, to %s: %s", to, text)
	}
	for _, secret := range []string{sh.ID, "hunter2", "127.0.0.1"} {
		if strings.Contains(text, secret) {
			t.Errorf("the notice tells %s: %s", secret, text)
		}
	}
	want(t, "again", ana.raw("GET", file, nil, nil), http.StatusOK)
	want(t, "bob", unlock(sh.ID).raw("GET", file, nil, nil), http.StatusOK)
	<-srv.Messages
	app.wait()
	if n := len(srv.Messages); n != 0 {
		t.Errorf("%d emails too many", n)
	}
}

// With the mail server gone, the download goes through and counts all the same.
func TestJourneyDownloadNoticeMailDown(t *testing.T) {
	app := newTestAppWith(t, func(c *config.Config) {
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", 1, "none", "share@kipitshare.test"
	})
	adm := app.setUp(t)
	want(t, "upload", adm.raw("POST", "/api/v1/files?name=film.mkv", strings.NewReader("0123456789"), nil), http.StatusCreated)
	var sh share
	want(t, "share", adm.do("POST", "/api/v1/shares", map[string]any{"fileId": adm.library()["film.mkv"].ID, "expiresIn": 3600,
		"notifyOnDownload": true}, &sh), http.StatusCreated)
	ana := app.recipient(t)
	want(t, "unlock", ana.raw("POST", "/d/"+sh.ID+"/unlock", nil, nil), http.StatusNoContent)
	if r := ana.raw("GET", "/d/"+sh.ID+"/file", nil, nil); r.status != http.StatusOK || string(r.body) != "0123456789" {
		t.Fatalf("download: %d %q", r.status, r.body)
	}
	app.wait()
	if n := adm.shares("all")[sh.ID].Downloads; n != 1 {
		t.Errorf("%d downloads counted", n)
	}
}
