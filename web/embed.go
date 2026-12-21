// Package web embeds the two built React apps: the admin app (web/dist/admin) and the download page
// (web/dist/download, served under /d/).
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

func sub(dir string) fs.FS {
	f, err := fs.Sub(distFS, "dist/"+dir)
	if err != nil {
		panic(err)
	}
	return f
}

// Handler serves the admin app's assets and falls back to its index.html for its routes; / is the homepage for whom
// visitor says (and whether they may make an account), appURL the address it, robots.txt and sitemap.xml name.
func Handler(appURL string, visitor func(*http.Request) (home, register bool)) http.Handler {
	return handler(site{sub("admin"), strings.TrimRight(appURL, "/"), visitor})
}

func handler(s site) http.Handler {
	dist := s.dist
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		switch {
		case p == "" && s.home(w, r):
			return
		case homeFile(p):
			http.Redirect(w, r, "/", http.StatusMovedPermanently)
			return
		case p == "robots.txt":
			s.robots(w)
			return
		case p == "sitemap.xml":
			s.sitemap(w)
			return
		}
		if p != "" {
			if _, err := fs.Stat(dist, p); err == nil {
				cache(w, p)
				files.ServeHTTP(w, r)
				return
			}
		}
		if strings.HasPrefix(p, "assets/") { // another release's file: index.html under its name would be cached for good
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		files.ServeHTTP(w, r2)
	})
}

// Download serves the download page under /d/: its assets, and its index.html for a share's link, answered 200 when
// found says the link has a share to show, else 404 with the same page.
func Download(found func(*http.Request) bool) http.Handler {
	dist := sub("download")
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/d/")
		// The page's files: its assets, and its icons, whose dotted names no share id has.
		if strings.HasPrefix(p, "assets/") || strings.Contains(p, ".") && !strings.Contains(p, "/") {
			if _, err := fs.Stat(dist, p); err != nil || p == "index.html" {
				http.NotFound(w, r)
				return
			}
			cache(w, p)
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/" + p
			files.ServeHTTP(w, r2)
			return
		}
		page, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		status := http.StatusNotFound
		if found(r) {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = w.Write(page)
	})
}

func cache(w http.ResponseWriter, p string) {
	if strings.HasPrefix(p, "assets/") { // Vite hashes these file names
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else { // icons: same names across releases, so checked each time
		w.Header().Set("Cache-Control", "no-cache")
	}
}
