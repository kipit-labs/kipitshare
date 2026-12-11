package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
)

func env(a *API) wired {
	v, _ := apis.Load(a)
	return v.(wired)
}

// putFile adds a file holding body to a's library.
func putFile(t *testing.T, a *API, name, body string) domain.File {
	t.Helper()
	f, err := env(a).lib.Put(context.Background(), name, int64(len(body)), strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// newShare makes a share of file ending in a day, changed by set.
func newShare(t *testing.T, a *API, file string, set func(*shares.New)) domain.Share {
	t.Helper()
	day := int64(86400)
	n := shares.New{FileID: file, ExpiresIn: &day}
	set(&n)
	sh, err := env(a).sh.Create(context.Background(), "", n)
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

func getShare(t *testing.T, a *API, id string) domain.Share {
	t.Helper()
	sh, err := env(a).st.GetShare(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

// recipient is a browser on a's public routes, at https://get.example.com, with its cookie jar and its IP.
type recipient struct {
	a   *API
	ip  string
	jar *cookiejar.Jar
}

func newRecipient(a *API, ip string) *recipient {
	jar, _ := cookiejar.New(nil)
	return &recipient{a: a, ip: ip, jar: jar}
}

func (rc *recipient) do(method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	u, _ := url.Parse("https://get.example.com" + path)
	r := httptest.NewRequest(method, u.String(), strings.NewReader(body))
	r.RemoteAddr = rc.ip + ":4242"
	for k, v := range header {
		r.Header.Set(k, v)
	}
	for _, c := range rc.jar.Cookies(u) {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	env(rc.a).pub.ServeHTTP(w, r)
	rc.jar.SetCookies(u, w.Result().Cookies())
	return w
}

func (rc *recipient) unlock(id, password string) *httptest.ResponseRecorder {
	return rc.do("POST", "/d/"+id+"/unlock", fmt.Sprintf(`{"password":%q}`, password), nil)
}

func (rc *recipient) get(path, rng string) *httptest.ResponseRecorder {
	if rng == "" {
		return rc.do("GET", path, "", nil)
	}
	return rc.do("GET", path, "", map[string]string{"Range": rng})
}

// A recipient's journey: the page, the info, the password, the file in one go and resumed; the limit ends the share
// for new recipients, while the one already in finishes.
func TestDownloadJourney(t *testing.T) {
	a := newAPI(t)
	f := putFile(t, a, "trip.mp4", "0123456789")
	two := 2
	sh := newShare(t, a, f.ID, func(n *shares.New) { n.Password, n.MaxDownloads, n.DisplayName = "hunter2", &two, "Our trip" })
	d := "/d/" + sh.ID
	if len(sh.ID) != 22 {
		t.Errorf("id %q isn't 128 bits in base64url", sh.ID)
	}

	ana := newRecipient(a, "198.51.100.7")
	if w := ana.get(d, ""); w.Code != http.StatusOK {
		t.Fatalf("page: %d", w.Code)
	}
	w := ana.get(d+"/info", "")
	var info shares.Info
	_ = json.Unmarshal(w.Body.Bytes(), &info)
	if w.Code != http.StatusOK || info.Name != "Our trip" || info.Size != 10 || *info.DownloadsLeft != 2 || !info.Password ||
		info.Unlocked || !info.ExpiresAt.Equal(sh.ExpiresAt) {
		t.Fatalf("info: %d %s", w.Code, w.Body)
	}
	if w := ana.get(d+"/file", ""); w.Code != http.StatusSeeOther || w.Header().Get("Location") != d {
		t.Fatalf("file before unlocking: %d %v", w.Code, w.Header())
	}
	if w := ana.unlock(sh.ID, "hunter3"); w.Code != http.StatusUnauthorized || code(t, w) != "wrong_password" {
		t.Fatalf("wrong password: %d %s", w.Code, w.Body)
	}
	w = ana.unlock(sh.ID, "hunter2")
	if w.Code != http.StatusNoContent {
		t.Fatalf("unlock: %d %s", w.Code, w.Body)
	}
	c := w.Result().Cookies()[0]
	if c.Name != downloadCookie || c.Path != d || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.MaxAge != 48*3600 {
		t.Errorf("cookie: %+v", c)
	}
	if w := ana.unlock(sh.ID, ""); w.Code != http.StatusNoContent || len(w.Result().Cookies()) != 1 || w.Result().Cookies()[0].Value != c.Value {
		t.Errorf("unlocking again opens another session: %d %v", w.Code, w.Result().Cookies())
	}
	if w := ana.get(d+"/info", ""); !strings.Contains(w.Body.String(), `"unlocked":true`) {
		t.Errorf("info unlocked: %s", w.Body)
	}

	// Started, cut, resumed twice: one download.
	if w := ana.get(d+"/file", "bytes=0-3"); w.Code != http.StatusPartialContent || w.Body.String() != "0123" {
		t.Fatalf("first range: %d %q", w.Code, w.Body)
	}
	if n := getShare(t, a, sh.ID).Downloads; n != 0 {
		t.Fatalf("a part counted: %d", n)
	}
	for range 2 {
		if w := ana.get(d+"/file", "bytes=4-"); w.Code != http.StatusPartialContent || w.Body.String() != "456789" {
			t.Fatalf("resume: %d %q", w.Code, w.Body)
		}
	}
	if w := ana.get(d+"/file", ""); w.Code != http.StatusOK || w.Body.String() != "0123456789" {
		t.Fatalf("whole: %d", w.Code)
	}
	if n := getShare(t, a, sh.ID).Downloads; n != 1 {
		t.Fatalf("downloads after one session's tries: %d", n)
	}

	// A second recipient's download manager asks the end first: it counts once he holds the whole file. That reaches
	// the limit: the share ends; nobody new gets in; he may resume.
	bob := newRecipient(a, "203.0.113.5")
	if w := bob.unlock(sh.ID, "hunter2"); w.Code != http.StatusNoContent {
		t.Fatalf("bob's unlock: %d", w.Code)
	}
	if w := bob.get(d+"/file", "bytes=5-9"); w.Code != http.StatusPartialContent {
		t.Fatalf("bob: %d", w.Code)
	}
	if n := getShare(t, a, sh.ID).Downloads; n != 1 {
		t.Fatalf("the file's end alone counted: %d", n)
	}
	if w := bob.get(d+"/file", "bytes=0-4"); w.Code != http.StatusPartialContent {
		t.Fatalf("bob's start: %d", w.Code)
	}
	if got := getShare(t, a, sh.ID); got.Downloads != 2 || got.EndReason != domain.EndLimit {
		t.Fatalf("at the limit: %+v", got)
	}
	cid := newRecipient(a, "203.0.113.6")
	if w := cid.unlock(sh.ID, "hunter2"); w.Code != http.StatusNotFound {
		t.Errorf("unlock past the limit: %d", w.Code)
	}
	if w := cid.get(d, ""); w.Code != http.StatusNotFound {
		t.Errorf("page past the limit: %d", w.Code)
	}
	if w := bob.get(d, ""); w.Code != http.StatusOK {
		t.Errorf("bob's page past the limit: %d", w.Code)
	}
	if w := bob.get(d+"/file", "bytes=0-4"); w.Code != http.StatusPartialContent {
		t.Errorf("bob resuming past the limit: %d", w.Code)
	}
}

// Range, If-Range, ETag, Last-Modified and the headers a download client relies on.
func TestFileContract(t *testing.T) {
	a := newAPI(t)
	f := putFile(t, a, "été 2026.txt", "0123456789")
	sh := newShare(t, a, f.ID, func(*shares.New) {})
	d := "/d/" + sh.ID
	rc := newRecipient(a, "198.51.100.7")
	rc.unlock(sh.ID, "")

	w := rc.do("HEAD", d+"/file", "", nil)
	h := w.Header()
	etag := h.Get("ETag")
	if w.Code != http.StatusOK || w.Body.Len() != 0 || h.Get("Content-Length") != "10" || h.Get("Accept-Ranges") != "bytes" ||
		!strings.HasPrefix(etag, `"`) || h.Get("Last-Modified") == "" || h.Get("Cache-Control") != "private, no-store" ||
		h.Get("Content-Type") != "application/octet-stream" ||
		h.Get("Content-Disposition") != `attachment; filename*=utf-8''%C3%A9t%C3%A9%202026.txt` {
		t.Fatalf("head: %d %v", w.Code, h)
	}
	if n := getShare(t, a, sh.ID).Downloads; n != 0 {
		t.Errorf("HEAD counted")
	}
	if w := rc.do("GET", d+"/file", "", map[string]string{"Range": "bytes=2-3", "If-Range": etag}); w.Code != http.StatusPartialContent ||
		w.Body.String() != "23" || w.Header().Get("Content-Range") != "bytes 2-3/10" {
		t.Errorf("If-Range with the ETag: %d %q %v", w.Code, w.Body, w.Header())
	}
	if w := rc.do("GET", d+"/file", "", map[string]string{"Range": "bytes=2-3", "If-Range": `"other"`}); w.Code != http.StatusOK ||
		w.Body.Len() != 10 {
		t.Errorf("If-Range with another ETag: %d", w.Code)
	}
	if n := getShare(t, a, sh.ID).Downloads; n != 1 {
		t.Errorf("the whole file after a stale If-Range: %d downloads", n)
	}
	if w := rc.do("GET", d+"/file", "", map[string]string{"If-None-Match": etag}); w.Code != http.StatusNotModified {
		t.Errorf("If-None-Match: %d", w.Code)
	}
	if w := rc.get(d+"/file", "bytes=20-"); w.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Errorf("past the end: %d", w.Code)
	}
	if w := rc.get(d+"/file", "bytes=0-1,8-9"); w.Code != http.StatusPartialContent ||
		!strings.HasPrefix(w.Header().Get("Content-Type"), "multipart/byteranges") {
		t.Errorf("two ranges: %d %v", w.Code, w.Header())
	}
}

// The cookie opens its own share only: the browser keeps it to the share's path, and the server to its share.
func TestCookieScope(t *testing.T) {
	a := newAPI(t)
	f := putFile(t, a, "a.txt", "aaaa")
	one, two := newShare(t, a, f.ID, func(*shares.New) {}), newShare(t, a, f.ID, func(*shares.New) {})
	rc := newRecipient(a, "198.51.100.7")
	tok := rc.unlock(one.ID, "").Result().Cookies()[0].Value
	if w := rc.get("/d/"+two.ID+"/file", ""); w.Code != http.StatusSeeOther {
		t.Errorf("the other share in the same browser: %d", w.Code)
	}
	r := httptest.NewRequest("GET", "/d/"+two.ID+"/file", nil)
	r.AddCookie(&http.Cookie{Name: downloadCookie, Value: tok})
	w := httptest.NewRecorder()
	env(a).pub.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther {
		t.Errorf("one's token sent to two: %d", w.Code)
	}
}

// A session lives 6 h after its last request, 48 h at most; revoking or expiring the share stops it at once.
func TestSessionLife(t *testing.T) {
	a := newAPI(t)
	clock := env(a).clock
	f := putFile(t, a, "a.txt", "aaaa")
	sh := newShare(t, a, f.ID, func(n *shares.New) { week := int64(7 * 86400); n.ExpiresIn = &week })
	file := "/d/" + sh.ID + "/file"
	rc := newRecipient(a, "198.51.100.7")
	rc.unlock(sh.ID, "")
	for range 9 { // 45 h of a request every 5 h
		clock.add(5 * time.Hour)
		if w := rc.get(file, "bytes=0-0"); w.Code != http.StatusPartialContent {
			t.Fatalf("after %v: %d", clock.Now(), w.Code)
		}
	}
	clock.add(3*time.Hour + time.Second)
	if w := rc.get(file, "bytes=0-0"); w.Code != http.StatusSeeOther {
		t.Errorf("past 48 h: %d", w.Code)
	}
	rc.unlock(sh.ID, "")
	clock.add(6*time.Hour + time.Second)
	if w := rc.get(file, "bytes=0-0"); w.Code != http.StatusSeeOther {
		t.Errorf("idle 6 h: %d", w.Code)
	}

	rc.unlock(sh.ID, "")
	if err := env(a).sh.Revoke(context.Background(), sh.ID); err != nil {
		t.Fatal(err)
	}
	if w := rc.get(file, ""); w.Code != http.StatusNotFound {
		t.Errorf("revoked: %d", w.Code)
	}
	other := newShare(t, a, f.ID, func(n *shares.New) { hour := int64(3600); n.ExpiresIn = &hour })
	rc.unlock(other.ID, "")
	clock.add(time.Hour)
	if w := rc.get("/d/"+other.ID+"/file", ""); w.Code != http.StatusNotFound {
		t.Errorf("past its end, not swept yet: %d", w.Code)
	}
}
