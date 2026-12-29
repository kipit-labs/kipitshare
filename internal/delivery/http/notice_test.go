package http

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kipit-labs/kipitshare/internal/config"
)

// The creator asks for a notice of the downloads when making or changing a share; nobody asks for someone else, and
// a server without mail refuses it.
func TestNotifyOnDownload(t *testing.T) {
	a := newAPIWith(t, func(c *config.Config) { c.SMTPHost = "smtp.example.com" })
	admin := session(t, do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","name":"Admin","password":"correct horse battery"}`, "", ""))
	ana := member(t, a, "ana@b.c", "Ana")
	f := putFile(t, a, "trip.mp4", "0123456789")
	call := func(a *API, cookie, method, path, body string, status int, on bool) shareView {
		t.Helper()
		w := do(a, method, path, body, cookie, "")
		var v shareView
		_ = json.Unmarshal(w.Body.Bytes(), &v)
		if w.Code != status || status < 300 && v.NotifyOnDownload != on {
			t.Fatalf("%s %s: %d %s", method, body, w.Code, w.Body)
		}
		if status == http.StatusBadRequest {
			var e apiError
			if _ = json.Unmarshal(w.Body.Bytes(), &e); e.Code != "invalid_share" || e.Params["field"] != "notifyOnDownload" {
				t.Fatalf("%s %s: %s", method, body, w.Body)
			}
		}
		return v
	}
	asked := `{"fileId":"` + f.ID + `","expiresIn":3600,"notifyOnDownload":true}`
	v := call(a, ana, "POST", "/api/v1/shares", `{"fileId":"`+f.ID+`","expiresIn":3600}`, http.StatusCreated, false)
	path := "/api/v1/shares/" + v.ID
	call(a, admin, "PATCH", path, `{"notifyOnDownload":true}`, http.StatusBadRequest, false)
	call(a, ana, "PATCH", path, `{"notifyOnDownload":true}`, http.StatusOK, true)
	call(a, admin, "PATCH", path, `{"displayName":"Trip"}`, http.StatusOK, true)
	call(a, admin, "PATCH", path, `{"notifyOnDownload":false}`, http.StatusOK, false)
	call(a, ana, "POST", "/api/v1/shares", asked, http.StatusCreated, true)

	b := newAPI(t)
	bo := member(t, b, "bo@b.c", "Bo")
	f = putFile(t, b, "trip.mp4", "0123456789")
	call(b, bo, "POST", "/api/v1/shares", `{"fileId":"`+f.ID+`","expiresIn":3600,"notifyOnDownload":true}`, http.StatusBadRequest, false)
	v = call(b, bo, "POST", "/api/v1/shares", `{"fileId":"`+f.ID+`","expiresIn":3600,"notifyOnDownload":false}`, http.StatusCreated, false)
	call(b, bo, "PATCH", "/api/v1/shares/"+v.ID, `{"notifyOnDownload":true}`, http.StatusBadRequest, false)
}
