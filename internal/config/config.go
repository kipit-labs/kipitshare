// Package config reads kipitshare's settings from KIPITSHARE_* environment variables.
package config

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
)

type Config struct {
	// Addr is the HTTP listen address: every route, or only the public ones (/d/*) when AdminAddr is set.
	Addr string
	// AdminAddr, when set, is a second listener for the admin app, the accounts and the API (split mode): they then
	// don't exist on Addr.
	AdminAddr string
	// DataDir holds the SQLite database. Must be on a local disk (never NFS/SMB).
	DataDir string
	// LogLevel is one of debug, info, warn, error.
	LogLevel string
	// SetupToken, if set, replaces the random token printed on first start
	// that is required to create the admin account.
	SetupToken string
	// RegistrationEnabled lets anyone create an account once the admin
	// exists. Off, only the admin's invites let people in.
	RegistrationEnabled bool
	// AppURL is the public URL, used in invite links.
	AppURL string
	// PublicURL is where recipients open share links (KIPITSHARE_PUBLIC_URL, AppURL by default): links are
	// PublicURL/d/{id}, and their cookies are Secure when it is https.
	PublicURL string
	// CookieSecure marks the session cookie Secure (__Host-) and turns on HSTS: on by default with an https AppURL.
	CookieSecure bool
	// RealIPHeader is the header a reverse proxy puts the client IP in, e.g.
	// CF-Connecting-IP; read only on requests from TrustedProxies.
	RealIPHeader   string
	TrustedProxies []netip.Prefix
	// SMTP* is the server email goes through (invites, password resets). With no host, the app sends no email.
	SMTPHost, SMTPSecurity, SMTPUsername, SMTPPassword, SMTPFrom string
	SMTPPort                                                     int
	// OIDC* is the OpenID Connect provider (kipitid) people sign in at; with no issuer, they sign in with passwords.
	OIDCIssuer, OIDCClientID, OIDCClientSecret string
	// LocalLoginOff (KIPITSHARE_LOCAL_LOGIN=false) stops passwords and passkeys signing in: the provider is the only way in.
	LocalLoginOff bool
	// SecretKey (KIPITSHARE_SECRET_KEY) seals the authenticator apps' keys in the database; without it, no one can turn
	// an authenticator app on (passkeys still serve as a second factor).
	SecretKey string
	// AdminMFAOptional (KIPITSHARE_ADMIN_MFA=false) lets admins without a second factor act as admins.
	AdminMFAOptional bool
	// AuditRetention is how long the audit log is kept (KIPITSHARE_AUDIT_RETENTION_DAYS); accounts.KeepAudit for ever.
	AuditRetention time.Duration
	// ScanInterval is how often the library is scanned for dropped files.
	ScanInterval time.Duration
	// ChunkMax is the most bytes a resumable upload's PATCH carries: under a proxy's cap on request bodies.
	ChunkMax int64
	// TLSDomains (KIPITSHARE_TLS_DOMAINS) turns on built-in TLS: the public listener gets Let's Encrypt certificates
	// for these names (TLS-ALPN-01), kept in DataDir/acme. ACMEEmail is the account's contact, optional;
	// ACMEHTTPAddr a plain HTTP listener for HTTP-01 that sends everything else to https.
	TLSDomains              []string
	ACMEEmail, ACMEHTTPAddr string
	// Version is the running build (set by main, not the environment).
	Version string
}

func Load() (Config, error) {
	addr, adminAddr := env("KIPITSHARE_ADDR", ":8080"), env("KIPITSHARE_ADMIN_ADDR", "")
	_, port, _ := net.SplitHostPort(addr)
	if adminAddr != "" { // the app's own URL is the admin listener's: passkeys and invites live there
		_, port, _ = net.SplitHostPort(adminAddr)
	}
	appURL := strings.TrimRight(env("KIPITSHARE_APP_URL", "http://localhost:"+port), "/")
	c := Config{
		Addr:                addr,
		AdminAddr:           adminAddr,
		DataDir:             env("KIPITSHARE_DATA_DIR", "/data"),
		LogLevel:            env("KIPITSHARE_LOG_LEVEL", "info"),
		SetupToken:          env("KIPITSHARE_SETUP_TOKEN", ""),
		RegistrationEnabled: env("KIPITSHARE_REGISTRATION_ENABLED", "false") == "true",
		AppURL:              appURL,
		PublicURL:           strings.TrimRight(env("KIPITSHARE_PUBLIC_URL", appURL), "/"),
		CookieSecure:        env("KIPITSHARE_COOKIE_SECURE", strconv.FormatBool(strings.HasPrefix(appURL, "https://"))) == "true",
		RealIPHeader:        strings.TrimSpace(env("KIPITSHARE_REAL_IP_HEADER", "")),
		TrustedProxies:      prefixes(env("KIPITSHARE_TRUSTED_PROXIES", "")),

		SMTPHost:     env("KIPITSHARE_SMTP_HOST", ""),
		SMTPSecurity: env("KIPITSHARE_SMTP_SECURITY", "starttls"),
		SMTPUsername: env("KIPITSHARE_SMTP_USERNAME", ""),
		SMTPPassword: env("KIPITSHARE_SMTP_PASSWORD", ""),
		SMTPFrom:     env("KIPITSHARE_SMTP_FROM", ""),

		OIDCIssuer:       strings.TrimRight(env("KIPITSHARE_OIDC_ISSUER", ""), "/"),
		OIDCClientID:     env("KIPITSHARE_OIDC_CLIENT_ID", ""),
		OIDCClientSecret: env("KIPITSHARE_OIDC_CLIENT_SECRET", ""),
		LocalLoginOff:    env("KIPITSHARE_LOCAL_LOGIN", "true") == "false",
		SecretKey:        env("KIPITSHARE_SECRET_KEY", ""),

		AdminMFAOptional: env("KIPITSHARE_ADMIN_MFA", "true") == "false",

		TLSDomains:   list(env("KIPITSHARE_TLS_DOMAINS", "")),
		ACMEEmail:    env("KIPITSHARE_ACME_EMAIL", ""),
		ACMEHTTPAddr: env("KIPITSHARE_ACME_HTTP_ADDR", ""),
	}
	var err error
	if c.ScanInterval, err = time.ParseDuration(env("KIPITSHARE_SCAN_INTERVAL", "5s")); err != nil || c.ScanInterval <= 0 {
		return c, errors.New("KIPITSHARE_SCAN_INTERVAL must be a duration such as 5s")
	}
	if c.ChunkMax, err = strconv.ParseInt(env("KIPITSHARE_CHUNK_MAX", strconv.Itoa(50<<20)), 10, 64); err != nil || c.ChunkMax < 1<<20 {
		return c, errors.New("KIPITSHARE_CHUNK_MAX must be a number of bytes, at least 1048576")
	}
	// At most a century: past 292 years a time.Duration overflows, into one that could delete the whole log.
	days, err := strconv.Atoi(env("KIPITSHARE_AUDIT_RETENTION_DAYS", "365"))
	if err != nil || days < 0 || days > 36500 {
		return c, errors.New("KIPITSHARE_AUDIT_RETENTION_DAYS must be a number of days, at most 36500, or 0 to keep the audit log for ever")
	}
	if c.AuditRetention = time.Duration(days) * 24 * time.Hour; days == 0 {
		c.AuditRetention = accounts.KeepAudit
	}
	if c.SMTPPort, err = strconv.Atoi(env("KIPITSHARE_SMTP_PORT", "587")); err != nil {
		return c, errors.New("KIPITSHARE_SMTP_PORT must be a number")
	}
	if c.RealIPHeader != "" && len(c.TrustedProxies) == 0 {
		return c, errors.New("KIPITSHARE_REAL_IP_HEADER needs KIPITSHARE_TRUSTED_PROXIES: the proxies allowed to set it")
	}
	if (c.OIDCIssuer == "") != (c.OIDCClientID == "") || (c.OIDCIssuer == "") != (c.OIDCClientSecret == "") {
		return c, errors.New("KIPITSHARE_OIDC_ISSUER, KIPITSHARE_OIDC_CLIENT_ID and KIPITSHARE_OIDC_CLIENT_SECRET go together")
	}
	if c.LocalLoginOff && c.OIDCIssuer == "" {
		return c, errors.New("KIPITSHARE_LOCAL_LOGIN=false needs KIPITSHARE_OIDC_ISSUER: no one could sign in")
	}
	if len(c.TLSDomains) == 0 && (c.ACMEEmail != "" || c.ACMEHTTPAddr != "") {
		return c, errors.New("KIPITSHARE_ACME_EMAIL and KIPITSHARE_ACME_HTTP_ADDR need KIPITSHARE_TLS_DOMAINS")
	}
	return c, nil
}

// list splits a comma-separated list, dropping blanks.
func list(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "kipitshare.db")
}

// prefixes parses a comma-separated list of CIDRs or addresses, skipping
// invalid entries.
func prefixes(list string) []netip.Prefix {
	var out []netip.Prefix
	for _, f := range strings.Split(list, ",") {
		f = strings.TrimSpace(f)
		if p, err := netip.ParsePrefix(f); err == nil {
			out = append(out, p.Masked())
		} else if a, err := netip.ParseAddr(f); err == nil {
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		}
	}
	return out
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
