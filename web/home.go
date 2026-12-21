package web

import (
	"bytes"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"slices"
	"strings"
)

// languages are the homepage's, the first for whoever asks for none of them.
var languages = []string{"en", "fr"}

// langCookie holds the language picked on this device; the app reads and writes it too (web/src/i18n).
const langCookie = "lang"

// site is what the admin app's address serves beside its files: the homepage at /, for the signed out.
type site struct {
	dist   fs.FS
	appURL string
	// visitor is whether r's browser gets the homepage at / (else the app), and whether it may make an account.
	visitor func(r *http.Request) (home, register bool)
}

// homeFile is whether p is a prerendered homepage (scripts/prerender.mjs): only / serves it.
func homeFile(p string) bool { return strings.HasPrefix(p, "home.") && strings.HasSuffix(p, ".html") }

// home answers / with the homepage, and is false when the app is to be served instead: someone signed in, or a build
// without the homepage (dev, Go tests). /?lang=fr picks the language.
func (s site) home(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Vary", "Cookie, Accept-Language") // the app's answer too: / differs with the session
	show, register := s.visitor(r)
	if !show {
		return false
	}
	name := "home." + language(r) + ".html"
	if register {
		name = "home." + language(r) + ".register.html"
	}
	page, err := fs.ReadFile(s.dist, name)
	if err != nil {
		return false
	}
	if lang := r.URL.Query().Get("lang"); slices.Contains(languages, lang) {
		http.SetCookie(w, &http.Cookie{Name: langCookie, Value: lang, Path: "/", MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return true
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(bytes.ReplaceAll(page, []byte("{{APP_URL}}"), []byte(html.EscapeString(s.appURL))))
	return true
}

// language is the one picked on this device, else the first of the browser's the homepage speaks. Browsers list them
// by preference: the q-values aren't needed.
func language(r *http.Request) string {
	if c, err := r.Cookie(langCookie); err == nil && slices.Contains(languages, c.Value) {
		return c.Value
	}
	for tag := range strings.SplitSeq(r.Header.Get("Accept-Language"), ",") {
		tag, _, _ = strings.Cut(strings.TrimSpace(tag), ";")
		base, _, _ := strings.Cut(tag, "-")
		if base = strings.ToLower(base); slices.Contains(languages, base) {
			return base
		}
	}
	return languages[0]
}

func (s site) robots(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = fmt.Fprintf(w, "User-agent: *\nDisallow: /api/\n\nSitemap: %s/sitemap.xml\n", s.appURL)
}

func (s site) sitemap(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/</loc></url>
</urlset>
`, html.EscapeString(s.appURL))
}
