package main

import (
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/client/clienttest"
)

// What stays of someone who deletes their account, leaves for kipitid alone, or is removed by an admin: the texts of
// those dialogs (accounts in web/src/locales) say this. The files, the folders, the shares with their links and
// passwords, and the activity stay; the API tokens and the unfinished uploads go.
func TestJourneyWhatStaysOfSomeone(t *testing.T) {
	remove := func(t *testing.T, admin, bo *client) {
		want(t, "an admin removes Bo", admin.do("DELETE", "/api/admin/users/"+me(t, bo).ID, nil, nil), http.StatusNoContent)
	}
	local := func(t *testing.T) (*testApp, *client, *client) {
		app := newTestApp(t)
		admin := app.setUp(t)
		return app, admin, app.join(t, admin, "bo@kipitshare.test", "Bo")
	}
	atKipitid := func(t *testing.T) (*testApp, *client, *client) {
		w := connected(t)
		admin := w.signInFrom(&clienttest.User{Subject: "sub-ana", Groups: []string{"kipitshare:admin"}, AMR: []string{"pwd", "mfa"}})
		return w.app, admin, w.signInFrom(&clienttest.User{Subject: "sub-bo", Groups: []string{"kipitshare:admin"}, AMR: []string{"pwd", "mfa"}})
	}
	for name, tc := range map[string]struct {
		with func(*testing.T) (*testApp, *client, *client)
		gone func(t *testing.T, admin, bo *client)
	}{
		"deletes an account made here": {local, func(t *testing.T, _, bo *client) {
			want(t, "Bo deletes their account", bo.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
		}},
		"leaves for kipitid alone": {atKipitid, func(t *testing.T, _, bo *client) {
			want(t, "Bo leaves", bo.do("DELETE", "/api/me", map[string]string{}, nil), http.StatusNoContent)
		}},
		"removed by an admin":             {local, remove},
		"of kipitid, removed by an admin": {atKipitid, remove},
	} {
		t.Run(name, func(t *testing.T) {
			app, admin, bo := tc.with(t)
			want(t, "a file", bo.raw("POST", "/api/v1/files?name=film.mkv", strings.NewReader("0123456789"), nil), http.StatusCreated)
			up := bo.raw("POST", "/api/v1/uploads", nil, map[string]string{"Tus-Resumable": "1.0.0", "Upload-Length": "11",
				"Upload-Metadata": "filename " + base64.StdEncoding.EncodeToString([]byte("half.mov"))})
			want(t, "an upload under way", up, http.StatusCreated)
			if err := errors.Join(os.MkdirAll(app.dir+"/library/Trip", 0o700), os.WriteFile(app.dir+"/library/Trip/a.txt", []byte("a"), 0o600)); err != nil {
				t.Fatal(err)
			}
			for range 2 { // a dropped file is taken once its size holds
				if err := app.scan(t.Context()); err != nil {
					t.Fatal(err)
				}
				app.clock.add(10 * time.Second)
			}
			var sh, folder share
			want(t, "a folder's share", bo.do("POST", "/api/v1/shares", map[string]any{"folder": "Trip", "password": "birch", "expiresIn": 86400}, &folder),
				http.StatusCreated)
			want(t, "a share", bo.do("POST", "/api/v1/shares", map[string]any{"fileId": bo.library()["film.mkv"].ID, "password": "maple", "expiresIn": 86400}, &sh),
				http.StatusCreated)
			want(t, "Bo's edit, in the activity with their name", bo.do("PATCH", "/api/v1/shares/"+sh.ID, map[string]any{"maxDownloads": 5}, nil), http.StatusOK)
			tok := newToken(t, bo, "bo's script")
			want(t, "their token", app.bot(t, tok.Secret).do("GET", "/api/v1/files", nil, nil), http.StatusOK)
			var before []map[string]any
			want(t, "activity", admin.do("GET", "/api/v1/history", nil, &before), http.StatusOK)

			tc.gone(t, admin, bo)

			want(t, "Bo, signed out", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
			if files := admin.library(); files["film.mkv"].ID == "" || files["Trip/a.txt"].ID == "" {
				t.Errorf("their files: %v", files)
			}
			if live := admin.shares("active"); len(live) != 2 || live[folder.ID].ID == "" {
				t.Errorf("their shares: %v", live)
			}
			var pw struct{ Password string }
			want(t, "their share's password, for an admin", admin.do("GET", "/api/v1/shares/"+sh.ID+"/password", nil, &pw), http.StatusOK)
			r := app.recipient(t)
			want(t, "their link opens", r.raw("POST", "/d/"+sh.ID+"/unlock", strings.NewReader(`{"password":"maple"}`), nil), http.StatusNoContent)
			if got := r.raw("GET", "/d/"+sh.ID+"/file", nil, nil); got.String() != "0123456789" || pw.Password != "maple" {
				t.Errorf("their link: %d %s, password %q", got.status, got, pw.Password)
			}
			want(t, "their token", app.bot(t, tok.Secret).do("GET", "/api/v1/files", nil, nil), http.StatusUnauthorized, "invalid_token")
			var after []map[string]any
			want(t, "activity", admin.do("GET", "/api/v1/history", nil, &after), http.StatusOK)
			// Newest first: what came since is on top.
			if len(before) < 3 || len(after) < len(before) || !reflect.DeepEqual(after[len(after)-len(before):], before) {
				t.Errorf("activity: %+v, was %+v", after, before)
			}
			if left := rows(t, app.dir+"/kipitshare.db")["uploads"]; len(left) != 0 {
				t.Errorf("their unfinished upload: %v", left)
			}
		})
	}
}
