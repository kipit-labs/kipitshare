package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/accounts/passkeys"
	"github.com/kipit-labs/kipitid/accounts/security"
	"github.com/kipit-labs/kipitid/accounts/smtp"
	kipitidclient "github.com/kipit-labs/kipitid/client"
	"golang.org/x/crypto/acme/autocert"

	"github.com/kipit-labs/kipitshare/internal/config"
	httpdelivery "github.com/kipit-labs/kipitshare/internal/delivery/http"
	"github.com/kipit-labs/kipitshare/internal/delivery/mcp"
	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/ids"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/argon2"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/files"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/kipitid"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitshare/internal/usecase/library"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
	"github.com/kipit-labs/kipitshare/internal/usecase/tokens"
	"github.com/kipit-labs/kipitshare/internal/usecase/users"
	"github.com/kipit-labs/kipitshare/web"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

// serveDemo, in the browser's build, takes the place of serve (demo_js.go).
var serveDemo func() error

func main() {
	run := serve
	if serveDemo != nil {
		run = serveDemo
	}
	if len(os.Args) > 1 && os.Args[1] == "leave-kipitid" {
		run = func() error { return leaveCmd(os.Args[2:]) }
	}
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Version = version

	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		level = slog.LevelInfo
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	st, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()

	app, err := wire(ctx, cfg, st, log, domain.SystemClock{})
	if err != nil {
		return err
	}
	defer func() { _ = app.close() }()
	servers := listeners(ctx, cfg, app)
	errc := make(chan error, len(servers))
	for _, srv := range servers {
		go func() {
			log.Info("kipitshare listening", "addr", srv.Addr, "serves", srv.serves, "tls", srv.TLSConfig != nil, "version", version)
			if srv.TLSConfig != nil {
				errc <- srv.ListenAndServeTLS("", "")
			} else {
				errc <- srv.ListenAndServe()
			}
		}()
	}
	select {
	case err = <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, srv := range servers {
		err = errors.Join(err, srv.Shutdown(shutdown))
	}
	app.wait()
	return err
}

// listener is a server and what it serves, for the log.
type listener struct {
	*http.Server
	serves string
}

// listeners are the servers cfg asks for: one for everything, or the public and the admin ones in split mode. With
// built-in TLS the public one gets its certificates from Let's Encrypt on the first handshake for a name it serves
// (nothing is fetched at start-up), and KIPITSHARE_ACME_HTTP_ADDR adds a plain listener that answers HTTP-01 and
// sends the rest to https.
func listeners(ctx context.Context, cfg config.Config, app wired) []listener {
	list := []listener{{server(ctx, cfg.Addr, app.both), "all"}}
	if cfg.AdminAddr != "" {
		list = []listener{{server(ctx, cfg.Addr, app.public), "download links"}, {server(ctx, cfg.AdminAddr, app.admin), "admin"}}
	}
	if len(cfg.TLSDomains) == 0 {
		return list
	}
	m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(cfg.TLSDomains...),
		Cache: autocert.DirCache(filepath.Join(cfg.DataDir, "acme")), Email: cfg.ACMEEmail}
	list[0].TLSConfig = m.TLSConfig()
	if cfg.ACMEHTTPAddr != "" {
		list = append(list, listener{server(ctx, cfg.ACMEHTTPAddr, m.HTTPHandler(nil)), "ACME challenges, redirects to https"})
	}
	return list
}

func server(ctx context.Context, addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
}

// wired is the app wire built.
type wired struct {
	// public serves the recipients' routes only (/d/*), admin the admin app, the accounts and the API, both all of
	// them: one listener, or two in split mode. Each has /healthz.
	public, admin, both http.Handler
	// wait returns once the emails on their way are sent.
	wait func()
	// sync pulls kipitid's changes now, nil when not connected to it.
	sync func(context.Context) error
	// close lets go of the volume, once nothing serves anymore.
	close func() error
	// scan looks at the library now, as the scan every KIPITSHARE_SCAN_INTERVAL does.
	scan func(context.Context) error
	// sweep ends the shares past their end and deletes what they leave, as the sweep every minute does.
	sweep func(context.Context) error
}

// connect is kipitid's sync, when cfg's provider is kipitid: the puller the accounts module's links go through.
// Nothing when the provider isn't kipitid, or there is none; an error when it can't be told (waiting for the issuer
// first), or when kipitid's sync wrote the database, so the app doesn't run on a copy of kipitid's people that no
// longer follows it.
func connect(ctx context.Context, cfg config.Config, st *sqlite.Store, log *slog.Logger) (*kipitidclient.Puller, error) {
	people := st.People(cfg.OIDCIssuer)
	// A database kipitid's sync wrote holds its people: their bans and deletions would no longer reach it.
	disconnected := func() (*kipitidclient.Puller, error) {
		if cur, err := people.Cursor(ctx); err != nil {
			return nil, err
		} else if cur != (kipitidclient.Cursor{}) {
			return nil, errors.New("this database holds kipitid's people: it runs connected to kipitid only, until it leaves it. " +
				"To leave and keep everyone, set the KIPITSHARE_OIDC_* settings back and run: " +
				"kipitshare leave-kipitid <email of the admin to be>")
		}
		return nil, nil
	}
	if cfg.OIDCIssuer == "" {
		return disconnected()
	}
	// The sync's own client: the API's signs people in. Each try is a new one: a client gives a failed discovery
	// again for a while instead of asking.
	var c *kipitidclient.Client
	ok, err := waitForIssuer(ctx, func(ctx context.Context) (bool, error) {
		c = kipitidclient.New(kipitidclient.Config{Issuer: cfg.OIDCIssuer, ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
			AppURL: cfg.AppURL, SecureCookies: cfg.CookieSecure}, nil)
		return c.IsKipitid(ctx)
	}, sleep, log)
	if err != nil {
		return nil, fmt.Errorf("can't tell whether the provider is kipitid: %w", err)
	}
	if !ok {
		return disconnected()
	}
	if err := people.FillAvatarIDs(ctx); err != nil {
		return nil, err
	}
	puller := c.Puller(people, kipitid.NoFriendships{})
	puller.Log = log
	log.Info("connected to kipitid: its bans, sign-outs and deletions reach kipitshare")
	return puller, nil
}

// deviceKeySetting holds the key signing the known-device cookies, hex, made on first start: a restart doesn't forget
// the devices (and lock their owners out behind the per-email sign-in lock).
const deviceKeySetting = "device_key"

func deviceKey(ctx context.Context, st domain.SettingRepository) ([]byte, error) {
	v, err := st.Setting(ctx, deviceKeySetting)
	if err != nil {
		return nil, err
	}
	if v == "" {
		key := make([]byte, 32)
		_, _ = rand.Read(key) // crypto/rand never fails
		v = hex.EncodeToString(key)
		if err := st.SetSetting(ctx, deviceKeySetting, v); err != nil {
			return nil, err
		}
	}
	return hex.DecodeString(v)
}

// accountOptions are the accounts module's options any use of it here needs, the leave command's too.
func accountOptions(cfg config.Config, log *slog.Logger) accounts.Options[domain.User] {
	return accounts.Options[domain.User]{Account: func(u *domain.User) *accounts.Account { return &u.Account },
		Hasher: security.NewBcryptHasher(0), Log: log, NewID: ids.New, Name: "kipitshare", AppURL: cfg.AppURL,
		AdminMFAOptional: cfg.AdminMFAOptional, AuditRetention: cfg.AuditRetention}
}

func homeProvider(issuer string) *accounts.Provider {
	return &accounts.Provider{Name: hostOf(issuer), Issuer: issuer}
}

// wire builds the app on an open store: the use cases, the API and the web apps behind the real-IP and
// security-header middleware. Connected to kipitid, its sync runs until ctx ends.
func wire(ctx context.Context, cfg config.Config, st *sqlite.Store, log *slog.Logger, clock domain.Clock) (wired, error) {
	opts := accountOptions(cfg, log)
	opts.SetupToken, opts.SetupTokenName, opts.Registration = cfg.SetupToken, "KIPITSHARE_SETUP_TOKEN", cfg.RegistrationEnabled
	opts.LocalOff, opts.KeyName = cfg.LocalLoginOff, "KIPITSHARE_SECRET_KEY"
	opts.Agents, opts.AgentScopes, opts.AgentDocument = st, mcp.Scopes, accountshttp.AgentDocument(cfg.AppURL)
	if v, err := passkeys.New(cfg.AppURL, "kipitshare"); err != nil {
		log.Info("passkeys off", "err", err)
	} else {
		opts.Passkeys = v
	}
	if cfg.SMTPHost != "" { // else no email
		sm, err := smtp.New(smtp.Config{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Security: cfg.SMTPSecurity, Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword, From: cfg.SMTPFrom})
		if err != nil {
			return wired{}, err
		}
		opts.Mailer = sm
	}
	var err error
	if cfg.SecretKey == "" {
		log.Info("authenticator apps off: no KIPITSHARE_SECRET_KEY to seal their keys with; passkeys still serve as a second factor")
	} else if opts.Secrets, err = security.NewSecrets(cfg.SecretKey); err != nil {
		return wired{}, err
	}
	noSecondFactor(opts, log)
	if opts.DeviceKey, err = deviceKey(ctx, st); err != nil {
		return wired{}, err
	}
	puller, err := connect(ctx, cfg, st, log)
	if err != nil {
		return wired{}, err
	}
	if cfg.OIDCIssuer != "" {
		opts.Home = homeProvider(cfg.OIDCIssuer)
		log.Info("OpenID Connect sign-in on", "issuer", cfg.OIDCIssuer, "local_login", !cfg.LocalLoginOff)
	}
	if puller != nil {
		opts.Kipitid = kipitid.Kipitid{Puller: puller, Links: st}
	}
	acc := accounts.New[domain.User](users.Repo{AccountRepository: st, Connected: puller != nil}, opts)
	if err := acc.InitAuth(ctx); err != nil {
		return wired{}, err
	}
	vol, err := files.Open(cfg.DataDir)
	if err != nil {
		return wired{}, err
	}
	lib := library.NewService(st, vol, clock, log)
	// Start-up does this much and no more: drop what a crash left in the incoming area, list the library.
	if err := errors.Join(lib.Sweep(ctx), lib.Scan(ctx)); err != nil {
		_ = vol.Close()
		return wired{}, err
	}
	go lib.Run(ctx, cfg.ScanInterval)
	sh := shares.NewService(st, st, lib, vol, argon2.Hasher{}, clock, log, cfg.PublicURL, cfg.AppURL, opts.Mailer)
	if err := sh.Sweep(ctx); err != nil {
		_ = vol.Close()
		return wired{}, err
	}
	go sh.Run(ctx, time.Minute)
	go lib.RunChecksums(ctx, sh.Sending)
	services := httpdelivery.Services{Accounts: acc, Users: users.NewService(st, puller != nil), PasskeysOff: opts.Passkeys == nil,
		Library: lib, ChunkMax: cfg.ChunkMax, Shares: sh,
		Tokens: tokens.NewService(st, clock), MCP: mcp.Handler(mcp.Services{Library: lib, Shares: sh}, cfg.AppURL, cfg.Version, log)}
	app := wired{wait: func() { acc.Wait(); sh.Wait() }, close: vol.Close, scan: lib.Scan, sweep: sh.Sweep}
	if puller != nil {
		// A sync, then the links kipitid didn't take yet: they need kipitid's people here first.
		app.sync = func(ctx context.Context) error {
			if err := puller.Sync(ctx); err != nil {
				return err
			}
			return acc.FinishLinks(ctx)
		}
		services.Poke = puller.Poke
		services.Kipitid = true
		services.Picture = puller.Picture
		services.Theme = puller.Theme
		go func() {
			if err := app.sync(ctx); err != nil && ctx.Err() == nil {
				log.Warn("kipitid's first sync", "err", err)
			}
			puller.Run(ctx, func(err error) { log.Warn("kipitid sync", "err", err) })
		}()
	}
	healthz := func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) }
	// Each listener has its own mux: a route of the other one isn't refused there, it doesn't exist (404).
	public := http.NewServeMux()
	public.HandleFunc("GET /healthz", healthz)
	pub := httpdelivery.NewPublic(sh, strings.HasPrefix(cfg.PublicURL, "https://"), log)
	pub.Mount(public, web.Download(pub.Found))
	admin := http.NewServeMux()
	admin.HandleFunc("GET /healthz", healthz)
	api := httpdelivery.New(services, cfg, log)
	admin.Handle("/api/", api)
	for _, p := range accountshttp.AgentPaths {
		admin.Handle(p, api)
	}
	admin.Handle("/", web.Handler(cfg.AppURL, api.Visitor))
	both := http.NewServeMux()
	both.Handle("/d/", public)
	both.Handle("/", admin)
	wrap := func(h http.Handler) http.Handler {
		return httpdelivery.RealIP(cfg.RealIPHeader, cfg.TrustedProxies)(httpdelivery.SecureHeaders(h, cfg.CookieSecure))
	}
	app.public, app.admin, app.both = wrap(public), wrap(admin), wrap(both)
	return app, nil
}

// noSecondFactor logs, as an error, a server where admins can't open the admin pages: they need a second factor, and
// none can be set up here. kipitshare starts all the same, as kipitid does: members aren't held back. With local login
// off, admins are the provider's, and its second factor counts. With KIPITSHARE_ADMIN_MFA=false none is needed.
func noSecondFactor(opts accounts.Options[domain.User], log *slog.Logger) {
	if opts.Secrets == nil && opts.Passkeys == nil && !opts.LocalOff && !opts.AdminMFAOptional {
		log.Error("admins can't open the admin pages: they need a second factor and none can be set up. Set KIPITSHARE_SECRET_KEY " +
			"(authenticator apps), or KIPITSHARE_APP_URL at a host name over HTTPS (passkeys)")
	}
}

// hostOf is the provider's host, as the sign-in pages name it.
func hostOf(issuer string) string {
	if u, err := url.Parse(issuer); err == nil && u.Host != "" {
		return u.Host
	}
	return issuer
}
