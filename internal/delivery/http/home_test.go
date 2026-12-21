package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitshare/internal/config"
)

// visit is what / is for a browser with the cookies given as name, value, …
func visit(a *API, path string, cookies ...string) (home, register bool) {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i < len(cookies); i += 2 {
		r.AddCookie(&http.Cookie{Name: cookies[i], Value: cookies[i+1]})
	}
	return a.Visitor(r)
}

// The homepage is for the signed out, a session that is no good included; the app keeps / for the setup, the signed
// in and a sign-in the provider sent back.
func TestVisitor(t *testing.T) {
	a := newAPI(t)
	if home, _ := visit(a, "/"); home {
		t.Error("a new instance shows the homepage, not its setup")
	}
	ana := member(t, a, "ana@b.c", "Ana")
	if home, register := visit(a, "/"); !home || register {
		t.Errorf("signed out: home %t, register %t", home, register)
	}
	if home, _ := visit(a, "/", sessionCookie, "forged"); !home {
		t.Error("a bad session doesn't get the homepage")
	}
	if home, _ := visit(a, "/", sessionCookie, ana); home {
		t.Error("signed in, / is the homepage")
	}
	if home, _ := visit(a, "/?external_error=oidc_expired"); home {
		t.Error("the provider's error isn't shown")
	}

	v, _ := apis.Load(a)
	if err := v.(wired).st.ExpireSession(context.Background(), accounts.HashToken(ana)); err != nil {
		t.Fatal(err)
	}
	if home, _ := visit(a, "/", sessionCookie, ana); !home {
		t.Error("an expired session doesn't get the homepage")
	}
}

// "Create an account" follows the sign-up page: open when the hoster says so, never with the provider the only way in.
func TestVisitorRegistration(t *testing.T) {
	for _, tt := range []struct{ open, localOff, want bool }{{false, false, false}, {true, false, true}, {true, true, false}} {
		a := newAPIWith(t, func(c *config.Config) { c.RegistrationEnabled, c.LocalLoginOff = tt.open, tt.localOff })
		member(t, a, "ana@b.c", "Ana")
		if home, register := visit(a, "/"); !home || register != tt.want {
			t.Errorf("%+v: home %t, register %t", tt, home, register)
		}
	}
}

// A database that can't be read is the app's to report.
func TestVisitorNoDatabase(t *testing.T) {
	a := newAPI(t)
	v, _ := apis.Load(a)
	_ = v.(wired).st.Close()
	if home, _ := visit(a, "/"); home {
		t.Error("the homepage hides that the accounts can't be read")
	}
}

// A sign-in waiting for its second step gets the app, which asks for it: the provider's callback may land on /. One no
// longer waiting gets the homepage.
func TestVisitorSecondStep(t *testing.T) {
	for _, secure := range []bool{false, true} {
		a := newAPIWith(t, func(c *config.Config) { c.CookieSecure, c.SecretKey = secure, "key" })
		prefix := ""
		if secure {
			prefix = "__Host-"
		}
		cookie := func(w *httptest.ResponseRecorder, name string) string {
			for _, c := range w.Result().Cookies() {
				if c.Name == prefix+name {
					return c.Value
				}
			}
			t.Fatalf("no %s cookie: %d %s", name, w.Code, w.Body)
			return ""
		}
		call := func(method, path, body, sess string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, path, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: prefix + sessionCookie, Value: sess})
			w := httptest.NewRecorder()
			a.ServeHTTP(w, r)
			return w
		}
		sess := cookie(call("POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","name":"Admin","password":"correct horse"}`, ""), sessionCookie)
		var totp struct{ Secret string }
		if err := json.Unmarshal(call("POST", "/api/me/totp", `{"password":"correct horse"}`, sess).Body.Bytes(), &totp); err != nil {
			t.Fatal(err)
		}
		if w := call("PUT", "/api/me/totp", `{"code":"`+accounts.TOTPCode(totp.Secret, time.Now())+`"}`, sess); w.Code != http.StatusOK {
			t.Fatalf("authenticator app: %d %s", w.Code, w.Body)
		}
		pending := cookie(call("POST", "/api/auth/login", `{"email":"admin@b.c","password":"correct horse"}`, ""), "kipitshare_mfa")
		if home, _ := visit(a, "/", prefix+"kipitshare_mfa", pending); home {
			t.Errorf("secure %t: the homepage hides the second step", secure)
		}
		if home, _ := visit(a, "/", prefix+"kipitshare_mfa", "gone"); !home {
			t.Errorf("secure %t: a second step that is over keeps the homepage away", secure)
		}
	}
}
