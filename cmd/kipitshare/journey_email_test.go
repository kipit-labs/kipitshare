package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitshare/internal/config"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/smtp/smtptest"
)

// Bo moves to another address: the link mailed there makes the change, only signed in to the account that asked; the
// old address is told, and only the new one signs in.
func TestJourneyChangeEmailByLink(t *testing.T) {
	srv := smtptest.NewServer(t)
	app := newTestAppWith(t, func(c *config.Config) {
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "kipitshare <share@kipitshare.test>"
	})
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitshare.test", "Bo")
	want(t, "wrong password", changeEmail(bo, "new@kipitshare.test", "a guess"), http.StatusBadRequest, "wrong_password")
	want(t, "taken", changeEmail(bo, "admin@kipitshare.test", password), http.StatusConflict, "email_taken")
	want(t, "ask", changeEmail(bo, "New@kipitshare.test", password), http.StatusAccepted)
	to, subject, body := text(t, <-srv.Messages)
	link, token, _ := strings.Cut(linkIn(t, body), "#token=")
	if to != "<new@kipitshare.test>" || subject != "Confirm your new email for kipitshare" || link != "http://kipitshare.test/confirm-email" {
		t.Fatalf("link emailed to %q: %q %q", to, subject, body)
	}
	if got := emailOf(t, bo); got != "bo@kipitshare.test" {
		t.Errorf("before the link is opened: %q", got)
	}

	confirm := func(c *client) response {
		return c.do("POST", "/api/me/email/confirm", map[string]string{"token": token}, nil)
	}
	want(t, "signed out", confirm(app.client(t)), http.StatusUnauthorized, "signed_out")
	want(t, "another account", confirm(admin), http.StatusBadRequest, "invalid_email_change")
	want(t, "confirm", confirm(bo), http.StatusOK)
	want(t, "link used", confirm(bo), http.StatusBadRequest, "invalid_email_change")
	app.wait()
	if to, subject, _ := text(t, <-srv.Messages); to != "<bo@kipitshare.test>" || subject != "Your kipitshare email was changed" {
		t.Errorf("notice to %q: %q", to, subject)
	}
	signsInOnlyWith(t, app, "new@kipitshare.test", "bo@kipitshare.test")
}

// Without a mail server the change is made at once.
func TestJourneyChangeEmailWithoutMail(t *testing.T) {
	app := newTestApp(t)
	bo := app.join(t, app.setUp(t), "bo@kipitshare.test", "Bo")
	want(t, "wrong password", changeEmail(bo, "new@kipitshare.test", "a guess"), http.StatusBadRequest, "wrong_password")
	want(t, "change", changeEmail(bo, "new@kipitshare.test", password), http.StatusOK)
	if got := emailOf(t, bo); got != "new@kipitshare.test" {
		t.Errorf("email = %q", got)
	}
	signsInOnlyWith(t, app, "new@kipitshare.test", "bo@kipitshare.test")
}

func changeEmail(c *client, email, password string) response {
	return c.do("PUT", "/api/me/email", map[string]string{"email": email, "password": password}, nil)
}

func emailOf(t *testing.T, c *client) string {
	t.Helper()
	var me struct{ Email string }
	want(t, "me", c.do("GET", "/api/me", nil, &me), http.StatusOK)
	return me.Email
}

func signsInOnlyWith(t *testing.T, app *testApp, email, old string) {
	t.Helper()
	login := func(email string) response {
		return app.client(t).do("POST", "/api/auth/login", map[string]string{"email": email, "password": password}, nil)
	}
	want(t, "the old address", login(old), http.StatusUnauthorized, "invalid_credentials")
	want(t, "the new one", login(email), http.StatusOK)
}
