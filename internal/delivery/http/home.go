package http

import (
	"net/http"

	"github.com/kipit-labs/kipitid/accounts"
)

// Visitor is whether / is the homepage for r's browser, and whether it may make an account here. The app keeps / for
// whoever it has something to show: someone signed in, the setup of a new instance, a sign-in waiting for its second
// step or sent back by the provider with an error; and when the accounts can't be read, to say so.
func (a *API) Visitor(r *http.Request) (home, register bool) {
	if r.URL.Query().Has("external_error") {
		return false, false
	}
	// As Protect does: the session notes the client it was last used from.
	ctx := accounts.WithClient(r.Context(), accounts.Client{UserAgent: r.UserAgent(), IP: clientIP(r)})
	st, err := a.svc.State(ctx, a.acc.SessionToken(r))
	if err != nil {
		a.log.Error("reading who asks for the homepage", "err", err)
		return false, false
	}
	if st.SetupRequired || st.User != nil {
		return false, false
	}
	name := "kipitshare_mfa" // the accounts module's cookie of a sign-in waiting for its second step
	if a.cfg.CookieSecure {
		name = "__Host-" + name
	}
	if c, err := r.Cookie(name); err == nil && len(a.svc.PendingMethods(ctx, c.Value)) > 0 {
		return false, false
	}
	return true, st.RegistrationOpen
}
