package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitshare/internal/config"
)

// KIPITSHARE_ADMIN_MFA=false lets an admin without a second factor act as admin; one who has a second factor still
// passes it.
func TestJourneyAdminMFAOptional(t *testing.T) {
	app := newTestApp(t)
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitshare.test", "Bo")
	want(t, "make Bo admin", admin.do("PUT", "/api/admin/users/"+me(t, bo).ID+"/groups/admin", nil, nil), http.StatusNoContent)
	login := func(app *testApp, email string, status int) *client {
		c := app.client(t)
		want(t, email+" signs in", c.do("POST", "/api/auth/login", map[string]string{"email": email, "password": password}, nil), status)
		return c
	}
	want(t, "Bo, by default", login(app, "bo@kipitshare.test", http.StatusOK).do("GET", "/api/admin/users", nil, nil), http.StatusForbidden, "mfa_setup_required")

	app = app.restarted(t, func(c *config.Config) { c.AdminMFAOptional = true })
	want(t, "Bo, with it optional", login(app, "bo@kipitshare.test", http.StatusOK).do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	want(t, "the admin, whose authenticator app is still asked for", login(app, "admin@kipitshare.test", http.StatusAccepted).
		do("GET", "/api/admin/users", nil, nil), http.StatusUnauthorized)
}

// kipitid's admins too: one who passed no second factor there acts as admin here only with it optional.
func TestJourneyAdminMFAOptionalAtKipitid(t *testing.T) {
	for optional, status := range map[bool]int{false: http.StatusForbidden, true: http.StatusOK} {
		k := clienttest.NewKipitid(t, "kipitshare", oidcSecret)
		w := connectTo(t, k, newTestAppWith(t, func(c *config.Config) {
			withOIDC(k.Provider, true)(c)
			c.AdminMFAOptional = optional
		}))
		admin := w.signInFrom(&clienttest.User{Subject: "sub-admin", Groups: []string{"kipitshare:admin"}, AMR: []string{"pwd"}})
		want(t, "members", admin.do("GET", "/api/admin/users", nil, nil), status)
	}
}

// The audit log's retention never touches the activity of shares and files, which has its own.
func TestJourneyAuditRetentionLeavesActivity(t *testing.T) {
	app := newTestAppWith(t, func(c *config.Config) { c.AuditRetention = 24 * time.Hour })
	admin := app.setUp(t)
	app.clock.add(time.Until(app.clock.Now()) - 48*time.Hour) // the app's time, two days before the accounts'
	want(t, "upload", admin.do("POST", "/api/v1/files?name=film.mkv", "bytes", nil), http.StatusCreated)
	app = app.restarted(t, func(c *config.Config) { c.AuditRetention = 24 * time.Hour })
	c := app.client(t)
	want(t, "an event, which prunes", c.do("POST", "/api/auth/login", map[string]string{"email": "eve@kipitshare.test", "password": password}, nil),
		http.StatusUnauthorized)
	var events []struct{ Kind string }
	want(t, "the activity", admin.do("GET", "/api/v1/history", nil, &events), http.StatusOK)
	if len(events) != 1 || events[0].Kind != "upload" {
		t.Errorf("activity = %+v", events)
	}
}

// The audit log goes back a year unless KIPITSHARE_AUDIT_RETENTION_DAYS says otherwise.
func TestJourneyAuditRetention(t *testing.T) {
	for name, tc := range map[string]struct {
		retention time.Duration
		left      int
	}{"a year by default": {0, 1}, "for ever": {accounts.KeepAudit, 2}} {
		app := newTestAppWith(t, func(c *config.Config) { c.AuditRetention = tc.retention })
		for _, age := range []time.Duration{366 * 24 * time.Hour, 364 * 24 * time.Hour} {
			if err := app.st.Record(t.Context(), accounts.AuditEvent{Kind: accounts.AuditSignInFailed, Email: "eve@kipitshare.test", At: time.Now().Add(-age)}); err != nil {
				t.Fatal(err)
			}
		}
		var old []struct{ Kind string }
		want(t, "the log", app.setUp(t).do("GET", "/api/admin/audit?email=eve@kipitshare.test", nil, &old), http.StatusOK)
		if len(old) != tc.left {
			t.Errorf("%s: %d old events left, want %d", name, len(old), tc.left)
		}
	}
}
