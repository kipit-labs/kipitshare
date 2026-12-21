package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// homeSite is a build with its homepages, for a browser visitor answers home and register for.
func homeSite(home, register bool) http.Handler {
	page := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return handler(site{fstest.MapFS{"index.html": page("app"), "home.en.html": page(`home en <link href="{{APP_URL}}/">`),
		"home.fr.html": page("home fr"), "home.en.register.html": page("register en"), "home.fr.register.html": page("register fr")},
		"https://share.example", func(*http.Request) (bool, bool) { return home, register }})
}

func get(h http.Handler, path, cookie, accept string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: "lang", Value: cookie})
	}
	r.Header.Set("Accept-Language", accept)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// / is the homepage for a visitor and the app for anyone else, never one from a cache in place of the other; every
// other route is the app's for both.
func TestHome(t *testing.T) {
	for _, tt := range []struct {
		home, register bool
		path, want     string
	}{
		{true, false, "/", `home en <link href="https://share.example/">`},
		{true, true, "/", "register en"},
		{false, true, "/", "app"},
		{true, true, "/login", "app"},
		{true, true, "/shares", "app"},
	} {
		w := get(homeSite(tt.home, tt.register), tt.path, "", "")
		if w.Code != http.StatusOK || w.Body.String() != tt.want || w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%+v: %d %q %v", tt, w.Code, w.Body, w.Header())
		}
		if tt.path == "/" && w.Header().Get("Vary") != "Cookie, Accept-Language" {
			t.Errorf("%+v: Vary %q", tt, w.Header().Get("Vary"))
		}
	}
	// A build without the homepage (dev, make ui-stub) has the app at /.
	bare := handler(site{fstest.MapFS{"index.html": {Data: []byte("app")}}, "", func(*http.Request) (bool, bool) { return true, true }})
	if w := get(bare, "/", "", ""); w.Body.String() != "app" {
		t.Errorf("no homepage built: %q", w.Body)
	}
}

// The language is the one picked on the device, else the browser's, else English.
func TestHomeLanguage(t *testing.T) {
	for _, tt := range []struct{ cookie, accept, want string }{
		{"", "", "home en"},
		{"", "fr-CA,fr;q=0.9,en;q=0.8", "home fr"},
		{"", "de-DE, en;q=0.5, fr;q=0.3", "home en"},
		{"", "de", "home en"},
		{"en", "fr", "home en"},
		{"fr", "en", "home fr"},
		{"xx", "fr", "home fr"},
	} {
		if got := get(homeSite(true, false), "/", tt.cookie, tt.accept).Body.String(); !strings.HasPrefix(got, tt.want) {
			t.Errorf("%+v: got %q", tt, got)
		}
	}

	w := get(homeSite(true, false), "/?lang=fr", "", "")
	c := w.Result().Cookies()
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" || len(c) != 1 || c[0].Name != "lang" || c[0].Value != "fr" {
		t.Errorf("picking French: %d %v", w.Code, w.Header())
	}
	if w := get(homeSite(true, false), "/?lang=xx", "", ""); w.Code != http.StatusOK || len(w.Result().Cookies()) != 0 {
		t.Errorf("picking an unknown language: %d %v", w.Code, w.Header())
	}
	if w := get(homeSite(false, false), "/?lang=fr", "", ""); w.Body.String() != "app" || len(w.Result().Cookies()) != 0 {
		t.Errorf("signed in, the language is the account's: %d %v", w.Code, w.Header())
	}
}

func TestHomeFiles(t *testing.T) {
	h := homeSite(true, true)
	for _, p := range []string{"/home.html", "/home.en.html", "/home.fr.register.html"} {
		if w := get(h, p, "", ""); w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/" {
			t.Errorf("%s: %d to %q", p, w.Code, w.Header().Get("Location"))
		}
	}
	if b := get(h, "/robots.txt", "", "").Body.String(); !strings.Contains(b, "Sitemap: https://share.example/sitemap.xml") {
		t.Errorf("robots.txt: %s", b)
	}
	if b := get(h, "/sitemap.xml", "", "").Body.String(); !strings.Contains(b, "<loc>https://share.example/</loc>") {
		t.Errorf("sitemap.xml: %s", b)
	}
}
