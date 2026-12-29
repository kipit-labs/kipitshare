package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
	"github.com/kipit-labs/kipitshare/internal/usecase/tokens"
)

var errTokenForbidden = coded(domain.ErrForbidden, "token_forbidden",
	"an API token reaches files, uploads, shares and the status only")

// tokenPaths are the paths an API token reaches, and those under them.
var tokenPaths = []string{"/api/v1/files", "/api/v1/uploads", "/api/v1/shares", "/api/v1/status"}

type tokenUser struct{}

// tokenRoute is whether an API token may call the route of pattern ("[METHOD ]/PATH").
func tokenRoute(pattern string) bool {
	_, path, _ := strings.Cut(pattern, "/")
	path = "/" + path
	if path == "/api/health" {
		return true
	}
	for _, p := range tokenPaths {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// bearer serves a request with an API token straight on mux, as the token's user, when the route lets tokens in;
// every other request goes to next. A token isn't a cookie a browser sends by itself: no cross-site check.
func (a *API) bearer(mux *http.ServeMux, tok *tokens.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		_, pattern := mux.Handler(r)
		if pattern == accounts.MCPPath && !strings.HasPrefix(secret, tokens.Prefix) { // an AI agent's: the accounts module's
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if !tokenRoute(pattern) {
			a.fail(w, errTokenForbidden)
			return
		}
		user, err := tok.User(r.Context(), secret)
		if err != nil {
			a.fail(w, err)
			return
		}
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), tokenUser{}, user)))
	})
}

// tokenView is a new token, with its secret: the only time anyone sees it.
type tokenView struct {
	domain.Token
	Secret string `json:"secret"`
}

func (a *API) mountTokens(mux *http.ServeMux, tok *tokens.Service, sh *shares.Service) {
	mux.HandleFunc("GET /api/v1/tokens", func(w http.ResponseWriter, r *http.Request) {
		list, err := tok.List(r.Context())
		a.reply(w, http.StatusOK, nonNil(list), err)
	})
	mux.HandleFunc("POST /api/v1/tokens", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			a.fail(w, fmt.Errorf("%w: %w", domain.ErrInvalid, err))
			return
		}
		t, secret, err := tok.Create(r.Context(), a.owner(r), body.Name)
		a.reply(w, http.StatusCreated, tokenView{t, secret}, err)
	})
	mux.HandleFunc("DELETE /api/v1/tokens/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, tok.Revoke(r.Context(), r.PathValue("id")))
	})
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := sh.Status(r.Context())
		a.reply(w, http.StatusOK, struct {
			shares.Status
			Version string `json:"version"` // the running build
		}{st, a.cfg.Version}, err)
	})
	// Not /api/v1/activity: EasyPrivacy blocks same-site requests ending in it, so ad blockers broke the page.
	mux.HandleFunc("GET /api/v1/history", func(w http.ResponseWriter, r *http.Request) {
		list, err := sh.Activity(r.Context(), r.URL.Query().Get("before"))
		a.reply(w, http.StatusOK, nonNil(list), err)
	})
}
