// Package http exposes the use cases over JSON/HTTP.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialhttp"

	"github.com/kipit-labs/kipitshare/internal/config"
	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/library"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
	"github.com/kipit-labs/kipitshare/internal/usecase/tokens"
	"github.com/kipit-labs/kipitshare/internal/usecase/users"
)

// Codes the API itself answers with, next to domain.Codes, accounts.Codes and accountshttp.Codes; each needs a
// translation under errors.<code> in web/src/locales.
var apiCodes []string

// Services are the use cases the API serves.
type Services struct {
	// Accounts is the accounts module's service; Users kipitshare's own of the accounts.
	Accounts *accounts.Service[domain.User]
	Users    *users.Service
	// Library keeps the files and the uploads; ChunkMax is the most a tus PATCH carries.
	Library  *library.Service
	ChunkMax int64
	Shares   *shares.Service
	Tokens   *tokens.Service
	// PasskeysOff is whether Accounts has no passkeys (the app URL isn't at a domain name): their routes aren't served.
	PasskeysOff bool
	// MCP serves AI agents their tools, once the accounts module let them in.
	MCP http.Handler
	// Poke is kipitid's poke, when connected to it: nil otherwise.
	Poke http.HandlerFunc
	// Picture is a person's picture of that version, from kipitid; nil when not connected to it.
	Picture func(ctx context.Context, userID, version string) ([]byte, error)
	// Theme is the look to take from kipitid, zero for the app's own: nil when not connected to it.
	Theme func() client.Theme
	// Kipitid is whether the provider is kipitid: its account page then links back here.
	Kipitid bool
}

type API struct {
	acc     *accountshttp.Server[domain.User]
	svc     *accounts.Service[domain.User]
	cfg     config.Config
	log     *slog.Logger
	limiter accountshttp.Limiter // forged sign-in callbacks, per network
	oidc    *client.Client       // nil: no provider
	kipitid bool
	theme   func() client.Theme // nil: not connected to kipitid
	handler http.Handler
}

func New(s Services, cfg config.Config, log *slog.Logger) *API {
	a := &API{svc: s.Accounts, cfg: cfg, log: log, limiter: accountshttp.NewLimiter(10, 15*time.Minute), kipitid: s.Kipitid, theme: s.Theme}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if cfg.OIDCIssuer != "" {
		a.oidc = newOIDC(a)
		mux.HandleFunc("GET "+client.StartPath, a.oidc.Start)
		mux.HandleFunc("GET "+client.CallbackPath, a.oidcCallback)
	}
	if s.Poke != nil {
		mux.HandleFunc("POST "+client.PokePath, s.Poke)
	}
	a.mountAccounts(mux, s)
	pictures := socialhttp.Options{Picture: s.Picture, WriteError: a.failPicture,
		CurrentUser: func(r *http.Request) (string, bool) { u, _, ok := a.acc.User(r); return u.ID, ok }}
	mux.HandleFunc(socialhttp.PictureRoute, pictures.ServePicture)
	a.mountLibrary(mux, s.Library, s.ChunkMax)
	a.mountShares(mux, s.Shares)
	a.mountTokens(mux, s.Tokens, s.Shares)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, accountshttp.CodeNotFound, "no such endpoint", nil)
	})
	a.handler = a.bearer(mux, s.Tokens, a.acc.Protect(mux))
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }

// failPicture is fail for the social module's error of a picture nobody has, which kipitshare's domain doesn't know.
func (a *API) failPicture(w http.ResponseWriter, _ *http.Request, err error) {
	if errors.Is(err, social.ErrNotFound) {
		err = domain.ErrNotFound
	}
	a.fail(w, err)
}

func (a *API) fail(w http.ResponseWriter, err error) { fail(a.log, w, err) }

// fail answers err: a coded error with its status and code, a kind of failure with the accounts module's code.
func fail(log *slog.Logger, w http.ResponseWriter, err error) {
	var ce *domain.Error
	switch {
	case errors.As(err, &ce):
		writeError(w, status(ce.Kind), ce.Code, ce.Msg, ce.Params)
	case domain.IsKind(err, domain.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, accounts.ErrSignedOut.Code, accounts.ErrSignedOut.Msg, nil)
	case domain.IsKind(err, domain.ErrInvalid):
		writeError(w, http.StatusBadRequest, accountshttp.CodeInvalid, err.Error(), nil)
	case domain.IsKind(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, accountshttp.CodeNotFound, "not found", nil)
	case domain.IsKind(err, domain.ErrConflict):
		writeError(w, http.StatusConflict, accountshttp.CodeConflict, "already exists", nil)
	case errors.Is(err, context.Canceled), errors.Is(err, io.ErrUnexpectedEOF):
		// The client went away (a reload, a closed tab, a body cut short): nobody reads the answer.
		log.Debug("request canceled", "err", err)
		w.WriteHeader(499)
	default:
		log.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, accountshttp.CodeInternal, "internal error", nil)
	}
}

// status is the HTTP status of a coded error's kind, kipitshare's or the accounts module's.
func status(kind error) int {
	switch {
	case domain.IsKind(kind, domain.ErrUnauthorized):
		return http.StatusUnauthorized
	case domain.IsKind(kind, domain.ErrForbidden):
		return http.StatusForbidden
	case domain.IsKind(kind, domain.ErrNotFound):
		return http.StatusNotFound
	case domain.IsKind(kind, domain.ErrConflict):
		return http.StatusConflict
	case domain.IsKind(kind, domain.ErrLimited):
		return http.StatusTooManyRequests
	case domain.IsKind(kind, domain.ErrUnavailable):
		return http.StatusServiceUnavailable
	case domain.IsKind(kind, domain.ErrTooLarge):
		return http.StatusRequestEntityTooLarge
	case domain.IsKind(kind, domain.ErrNoSpace):
		return http.StatusInsufficientStorage
	default:
		return http.StatusBadRequest
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Error  string         `json:"error"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, msg string, params map[string]any) {
	writeJSON(w, status, apiError{Error: msg, Code: code, Params: params})
}
