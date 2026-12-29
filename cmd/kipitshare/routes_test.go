package main

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/accounts/smtp/smtptest"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitshare/internal/config"
	"github.com/kipit-labs/kipitshare/internal/domain"
)

type access int

const (
	public access = iota
	member        // any signed-in user
	admin
	// agent is MCP: for an agent's token alone, a session is no way in.
	agent
)

// routeAccess is every API route and who may call it: kipitshare's own, and the accounts module's as accountshttp
// declares them (public, or under /api/admin for admins, else members).
var routeAccess = func() map[string]access {
	m := map[string]access{}
	for _, route := range accountsRoutes() {
		_, path := split(route)
		switch {
		case route == accounts.MCPPath:
			m[route] = agent
		case accountshttp.Public(route):
			m[route] = public
		case strings.HasPrefix(path, "/api/admin/"):
			m[route] = admin
		default:
			m[route] = member
		}
	}
	for route, who := range ownRoutes {
		m[route] = who
	}
	return m
}()

// accountsRoutes are the accounts module's routes as kipitshare mounts them connected to a provider: no outside
// providers, its home provider's link step.
func accountsRoutes() []string {
	return accountshttp.Options[domain.User]{ProvidersOff: true, Home: noHome{}, Agents: http.NotFoundHandler(),
		UpdateMe: func(context.Context, domain.User, func(any) error) (domain.User, error) { return domain.User{}, nil }}.Routes()
}

type noHome struct{}

func (noHome) Pending(*http.Request) (accounts.Identity, bool) { return accounts.Identity{}, false }
func (noHome) Claim(*http.Request) (accounts.Identity, func(bool), bool) {
	return accounts.Identity{}, nil, false
}
func (noHome) Drop(http.ResponseWriter, *http.Request) {}

func (noHome) SignOutURL(context.Context, string) (string, error) { return "", nil }

// ownRoutes are kipitshare's own API routes and who may call them.
var ownRoutes = map[string]access{
	"GET /api/health":             public,
	"GET /api/auth/oidc/start":    public,
	"GET /api/auth/oidc/callback": public,
	"POST /api/kipitid/poke":      public,

	"GET /api/social/people/{id}/picture": member,

	"GET /api/v1/files":                member,
	"POST /api/v1/files":               member,
	"DELETE /api/v1/files/{id}":        member,
	"DELETE /api/v1/folders":           member,
	"OPTIONS /api/v1/uploads":          member,
	"GET /api/v1/uploads":              member,
	"POST /api/v1/uploads":             member,
	"HEAD /api/v1/uploads/{id}":        member,
	"PATCH /api/v1/uploads/{id}":       member,
	"DELETE /api/v1/uploads/{id}":      member,
	"GET /api/v1/shares":               member,
	"POST /api/v1/shares":              member,
	"DELETE /api/v1/shares/{id}":       member,
	"PATCH /api/v1/shares/{id}":        member,
	"GET /api/v1/shares/{id}/password": member,
	"GET /api/v1/status":               member,
	"GET /api/v1/history":              member,
	"GET /api/v1/tokens":               member,
	"POST /api/v1/tokens":              member,
	"DELETE /api/v1/tokens/{id}":       member,
}

// tokenRoutes are the routes an API token reaches: files, uploads, shares and the status. Every other route answers
// a token with token_forbidden.
var tokenRoutes = func() map[string]bool {
	m := map[string]bool{"GET /api/health": true}
	for route := range ownRoutes {
		for _, p := range []string{"/api/v1/files", "/api/v1/uploads", "/api/v1/shares", "/api/v1/status"} {
			if strings.Contains(route, " "+p) {
				m[route] = true
			}
		}
	}
	return m
}()

// split is a route's method and path; MCP's has none, being any.
func split(route string) (method, path string) {
	if method, path, ok := strings.Cut(route, " "); ok {
		return method, path
	}
	return http.MethodPost, route
}

func path(pattern string) string {
	return strings.NewReplacer("{id}", "01JDZ0000000000000000000ZZ", "{sid}", "01JDZ0000000000000000000ZX", "{group}", "admin",
		"{user}", "01JDZ0000000000000000000ZY", "{code}", "NOSUCHCODE").Replace(pattern)
}

// Signed out, only public routes answer; members are refused admin routes. Connected to kipitid and
// sending email, so their routes are there too.
func TestRoutesRefuseWhoMayNotCallThem(t *testing.T) {
	srv := smtptest.NewServer(t)
	app := newTestAppWith(t, func(c *config.Config) {
		withOIDC(clienttest.NewKipitid(t, "kipitshare", oidcSecret).Provider, false)(c)
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "share@kipitshare.test"
	})
	adm := app.setUp(t)
	mem := app.join(t, adm, "member@kipitshare.test", "Member")
	anon := app.client(t)
	for route, who := range routeAccess {
		method, pattern := split(route)
		if route == "POST /api/auth/logout" {
			continue // would end the session the other checks use
		}
		t.Run(route, func(t *testing.T) {
			r := anon.do(method, path(pattern), "{}", nil)
			// a HEAD answer has no body to carry the code
			signedOut := r.status == http.StatusUnauthorized && (method == http.MethodHead || r.code() == "signed_out")
			if signedOut != (who != public) {
				t.Errorf("signed out: %d %s", r.status, r)
			}
			r = mem.do(method, path(pattern), "{}", nil)
			if refused := r.status == http.StatusForbidden && r.code() == "admin_only"; refused != (who == admin) {
				t.Errorf("member: %d %s", r.status, r)
			}
			if signedOut := r.status == http.StatusUnauthorized; who != public && signedOut != (who == agent) {
				t.Errorf("member signed out: %d %s", r.status, r)
			}
		})
	}
}

// A mutation from another site is refused before it reaches any route, even
// with a valid session; reads and the app itself are served with the
// security headers.
func TestCrossSiteAndHeaders(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	req, _ := http.NewRequest("POST", app.url+"/api/admin/invites", strings.NewReader(`{"email":"x@kipitshare.test"}`))
	req.Header.Set("Origin", "https://evil.example")
	res, err := adm.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site invite: %d", res.StatusCode)
	}
	var pending []any
	adm.do("GET", "/api/admin/invites", nil, &pending)
	if len(pending) != 0 {
		t.Errorf("cross-site invite created: %v", pending)
	}

	want(t, "unknown endpoint", adm.do("GET", "/api/nope", nil, nil), http.StatusNotFound, "not_found")
	for _, p := range []string{"/", "/shares", "/api/health", "/healthz"} {
		r := adm.do("GET", p, nil, nil)
		if r.status >= 300 || r.header.Get("X-Content-Type-Options") != "nosniff" || r.header.Get("Content-Security-Policy") == "" {
			t.Errorf("%s: %d %v", p, r.status, r.header)
		}
	}
}

// In split mode the public listener has the recipients' routes only: every admin and API route, the admin app's pages
// and assets included, is a 404 there, the same bytes as a path that exists nowhere. The download page and /healthz
// answer.
func TestSplitModePublicListener(t *testing.T) {
	app := newTestApp(t)
	pub := &client{t: t, base: app.publicURL, http: http.DefaultClient}
	unknown := pub.do("GET", "/no/such/path", nil, nil)
	if unknown.status != http.StatusNotFound {
		t.Fatalf("unknown path: %d", unknown.status)
	}
	routes := []string{"GET /", "GET /shares", "GET /assets/index.js", "GET /icon.svg",
		"GET /home.html", "GET /home.en.html", "GET /og.png", "GET /robots.txt", "GET /sitemap.xml"}
	for route := range routeAccess {
		routes = append(routes, route)
	}
	for _, route := range routes {
		method, pattern := split(route)
		r := pub.do(method, path(pattern), "{}", nil)
		if r.status != http.StatusNotFound || (method != http.MethodHead && !bytes.Equal(r.body, unknown.body)) {
			t.Errorf("%s on the public listener: %d %s", route, r.status, r)
		}
	}
	if r := pub.do("GET", "/healthz", nil, nil); r.status != http.StatusOK {
		t.Errorf("healthz: %d", r.status)
	}
	if r := pub.do("GET", "/d/q9Xc2LmA0vT7hKpR3sWbYe", nil, nil); r.status != http.StatusNotFound ||
		r.header.Get("Content-Type") != "text/html; charset=utf-8" || r.header.Get("Content-Security-Policy") == "" {
		t.Errorf("a link: %d %v", r.status, r.header)
	}
}

// The admin app's address has the homepage's files, naming the app URL. Which page / is, web and internal/delivery/http
// test: a stubbed build has no homepage.
func TestHomepageRoutes(t *testing.T) {
	anon := newTestApp(t).client(t)
	for path, says := range map[string]string{"/robots.txt": "http://kipitshare.test/sitemap.xml", "/sitemap.xml": "<loc>http://kipitshare.test/</loc>"} {
		if r := anon.do("GET", path, nil, nil); r.status != http.StatusOK || !strings.Contains(r.String(), says) {
			t.Errorf("%s: %d %s", path, r.status, r)
		}
	}
	if r := anon.do("GET", "/", nil, nil); r.status != http.StatusOK || r.header.Get("Vary") != "Cookie, Accept-Language" ||
		r.header.Get("Cache-Control") != "no-cache" {
		t.Errorf("/: %d %v", r.status, r.header)
	}
}

// An API token reaches files, uploads, shares and the status, as the user who made it; any other route, the
// accounts' and the admin pages' included, refuses it before anything else.
func TestTokenScope(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	bot := app.bot(t, newToken(t, adm, "scope").Secret)
	for route := range routeAccess {
		method, pattern := split(route)
		t.Run(route, func(t *testing.T) {
			r := bot.do(method, path(pattern), "{}", nil)
			switch refused := r.status == http.StatusForbidden && (method == http.MethodHead || r.code() == "token_forbidden"); {
			case tokenRoutes[route] && (refused || r.status == http.StatusUnauthorized):
				t.Errorf("token refused: %d %s", r.status, r)
			case !tokenRoutes[route] && !refused:
				t.Errorf("token let through: %d %s", r.status, r)
			}
		})
	}
}
