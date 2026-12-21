package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The admin app's routes get its index.html; a file of another release under /assets is missing, not the app.
func TestHandler(t *testing.T) {
	for path, want := range map[string]int{"/": http.StatusOK, "/shares": http.StatusOK, "/assets/index-gone.js": http.StatusNotFound} {
		rec := httptest.NewRecorder()
		Handler("", func(*http.Request) (bool, bool) { return false, false }).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
}

// A share's link gets the download page, 200 when found finds it, else 404; a missing asset is a plain 404.
func TestDownload(t *testing.T) {
	found := func(r *http.Request) bool { return r.URL.Path == "/d/found" }
	for path, want := range map[string]int{"/d/q9Xc2LmA0vT7hKpR3sWbYe": http.StatusNotFound, "/d/found": http.StatusOK,
		"/d/assets/index-gone.js": http.StatusNotFound, "/d/gone.svg": http.StatusNotFound, "/d/index.html": http.StatusNotFound} {
		rec := httptest.NewRecorder()
		Download(found).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want || strings.Contains(path, ".") && strings.Contains(rec.Body.String(), "<!doctype") {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
	rec := httptest.NewRecorder()
	Download(found).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/d/abc", nil))
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" || rec.Body.Len() == 0 {
		t.Errorf("link page: %q, %d bytes", ct, rec.Body.Len())
	}
}
