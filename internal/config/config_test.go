package config

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
)

func TestPrefixes(t *testing.T) {
	got := prefixes("10.42.0.0/16, 127.0.0.1,junk, ::1")
	want := []netip.Prefix{
		netip.MustParsePrefix("10.42.0.0/16"),
		netip.MustParsePrefix("127.0.0.1/32"),
		netip.MustParsePrefix("::1/128"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("prefixes = %v, want %v", got, want)
	}
}

func TestLoad(t *testing.T) {
	t.Setenv("KIPITSHARE_ADDR", ":9090")
	c, err := Load()
	if err != nil || c.AppURL != "http://localhost:9090" {
		t.Errorf("AppURL = %q (%v), want the listen port on localhost", c.AppURL, err)
	}
	if c.PublicURL != c.AppURL {
		t.Errorf("PublicURL = %q, want the app's by default", c.PublicURL)
	}
	t.Setenv("KIPITSHARE_PUBLIC_URL", "https://get.example.com/")
	if c, _ := Load(); c.PublicURL != "https://get.example.com" {
		t.Errorf("PublicURL = %q", c.PublicURL)
	}
	t.Setenv("KIPITSHARE_REAL_IP_HEADER", "CF-Connecting-IP")
	if _, err := Load(); err == nil {
		t.Error("a real IP header without trusted proxies was accepted")
	}
}

// Secure cookies follow the app URL's scheme unless set.
func TestCookieSecure(t *testing.T) {
	for _, tc := range []struct {
		appURL, set string
		want        bool
	}{
		{"", "", false},
		{"http://share.example.com", "", false},
		{"https://share.example.com", "", true},
		{"https://share.example.com", "false", false},
		{"http://share.example.com", "true", true},
	} {
		t.Setenv("KIPITSHARE_APP_URL", tc.appURL)
		t.Setenv("KIPITSHARE_COOKIE_SECURE", tc.set)
		if c, err := Load(); err != nil || c.CookieSecure != tc.want {
			t.Errorf("%q with %q: %v, %v", tc.appURL, tc.set, c.CookieSecure, err)
		}
	}
}

func TestSMTPPort(t *testing.T) {
	if c, err := Load(); err != nil || c.SMTPPort != 587 || c.SMTPSecurity != "starttls" {
		t.Errorf("defaults: %d %q %v", c.SMTPPort, c.SMTPSecurity, err)
	}
	t.Setenv("KIPITSHARE_SMTP_PORT", "four")
	if _, err := Load(); err == nil {
		t.Error("a port that isn't a number")
	}
}

// The provider's three settings go together, and only a provider lets local sign-in go.
func TestOIDC(t *testing.T) {
	if c, err := Load(); err != nil || c.OIDCIssuer != "" || c.LocalLoginOff {
		t.Errorf("defaults: %+v %v", c, err)
	}
	t.Setenv("KIPITSHARE_LOCAL_LOGIN", "false")
	if _, err := Load(); err == nil {
		t.Error("local login off with no provider")
	}
	t.Setenv("KIPITSHARE_OIDC_ISSUER", "https://id.example.com/")
	if _, err := Load(); err == nil {
		t.Error("an issuer with no client")
	}
	t.Setenv("KIPITSHARE_OIDC_CLIENT_ID", "kipitshare")
	t.Setenv("KIPITSHARE_OIDC_CLIENT_SECRET", "secret")
	if c, err := Load(); err != nil || c.OIDCIssuer != "https://id.example.com" || !c.LocalLoginOff {
		t.Errorf("connected: %+v %v", c, err)
	}
}

// Split mode: the app's URL defaults to the admin listener, where its pages are.
func TestAdminAddr(t *testing.T) {
	t.Setenv("KIPITSHARE_ADDR", ":8443")
	t.Setenv("KIPITSHARE_ADMIN_ADDR", "10.0.0.2:9090")
	if c, err := Load(); err != nil || c.AdminAddr != "10.0.0.2:9090" || c.AppURL != "http://localhost:9090" {
		t.Errorf("split = %q %q (%v)", c.AdminAddr, c.AppURL, err)
	}
}

// Built-in TLS: domains as a list; the ACME email and HTTP listener mean nothing without them.
func TestLoadTLS(t *testing.T) {
	t.Setenv("KIPITSHARE_TLS_DOMAINS", " share.example.com, get.example.com ,")
	t.Setenv("KIPITSHARE_ACME_EMAIL", "ops@example.com")
	t.Setenv("KIPITSHARE_ACME_HTTP_ADDR", ":8081")
	c, err := Load()
	if err != nil || !slices.Equal(c.TLSDomains, []string{"share.example.com", "get.example.com"}) ||
		c.ACMEEmail != "ops@example.com" || c.ACMEHTTPAddr != ":8081" {
		t.Errorf("TLS config %v %q %q (%v)", c.TLSDomains, c.ACMEEmail, c.ACMEHTTPAddr, err)
	}
	t.Setenv("KIPITSHARE_TLS_DOMAINS", "")
	if _, err := Load(); err == nil {
		t.Error("an ACME listener without TLS domains was accepted")
	}
}

// Only the exact word turns the admins' second factor off, so a typo keeps it on.
func TestAdminMFA(t *testing.T) {
	for v, optional := range map[string]bool{"": false, "true": false, "False": false, "0": false, "no": false, "false": true} {
		t.Setenv("KIPITSHARE_ADMIN_MFA", v)
		if c, err := Load(); err != nil || c.AdminMFAOptional != optional {
			t.Errorf("%q: optional %v (%v)", v, c.AdminMFAOptional, err)
		}
	}
}

func TestAuditRetention(t *testing.T) {
	const day = 24 * time.Hour
	for v, want := range map[string]time.Duration{"": 365 * day, "30": 30 * day, "0": accounts.KeepAudit} {
		t.Setenv("KIPITSHARE_AUDIT_RETENTION_DAYS", v)
		if c, err := Load(); err != nil || c.AuditRetention != want {
			t.Errorf("%q: %v (%v), want %v", v, c.AuditRetention, err, want)
		}
	}
	for _, v := range []string{"-1", "a year", "1.5", "213504"} { // the last overflows into under a day
		t.Setenv("KIPITSHARE_AUDIT_RETENTION_DAYS", v)
		if _, err := Load(); err == nil {
			t.Errorf("%q was accepted", v)
		}
	}
}
