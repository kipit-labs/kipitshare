package main

import (
	"net/http"
	"strings"
	"testing"
)

// A share ends at its limit while someone else still needs the file: the admin allows one more download and gives
// it a new password over the API; the next recipient gets in with the new password, not the old one.
func TestJourneyEditShare(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	want(t, "upload", adm.raw("POST", "/api/v1/files?name=film.mkv", strings.NewReader("0123456789"), nil), http.StatusCreated)
	var sh share
	want(t, "share", adm.do("POST", "/api/v1/shares", map[string]any{"fileId": adm.library()["film.mkv"].ID, "password": "old",
		"maxDownloads": 1, "expiresIn": 3600}, &sh), http.StatusCreated)
	d := "/d/" + sh.ID

	ana := app.recipient(t)
	want(t, "unlock", ana.raw("POST", d+"/unlock", strings.NewReader(`{"password":"old"}`), nil), http.StatusNoContent)
	want(t, "download", ana.raw("GET", d+"/file", nil, nil), http.StatusOK)
	bob := app.recipient(t)
	want(t, "bob, past the limit", bob.raw("POST", d+"/unlock", strings.NewReader(`{"password":"old"}`), nil), http.StatusNotFound)

	var edited share
	want(t, "edit", adm.do("PATCH", "/api/v1/shares/"+sh.ID, map[string]any{"maxDownloads": 2, "password": "new"}, &edited), http.StatusOK)
	if edited.State != "active" || edited.Downloads != 1 {
		t.Fatalf("edited: %+v", edited)
	}
	want(t, "the old password", bob.raw("POST", d+"/unlock", strings.NewReader(`{"password":"old"}`), nil), http.StatusUnauthorized,
		"wrong_password")
	want(t, "the new one", bob.raw("POST", d+"/unlock", strings.NewReader(`{"password":"new"}`), nil), http.StatusNoContent)
	want(t, "bob's download", bob.raw("GET", d+"/file", nil, nil), http.StatusOK)
	if s := adm.shares("ended")[sh.ID]; s.Downloads != 2 || s.EndReason != "limit" {
		t.Errorf("at the new limit: %+v", s)
	}
	want(t, "edit an unknown share", adm.do("PATCH", "/api/v1/shares/nope", map[string]any{}, nil), http.StatusNotFound)
}
