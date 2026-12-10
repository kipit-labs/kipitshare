package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
)

// shareView is a share as the API gives it.
type shareView struct {
	ID              string            `json:"id"`
	URL             string            `json:"url"`
	Name            string            `json:"name"` // what the recipient sees
	DisplayName     string            `json:"displayName"`
	State           domain.ShareState `json:"state"`
	EndReason       domain.EndReason  `json:"endReason,omitempty"`
	Downloads       int               `json:"downloads"`
	MaxDownloads    *int              `json:"maxDownloads"`
	Password        bool              `json:"password"`
	ExpiresAt       time.Time         `json:"expiresAt"`
	EndedAt         *time.Time        `json:"endedAt,omitempty"`
	DeleteFileOnEnd bool              `json:"deleteFileOnEnd"`
	FailedAttempts  int               `json:"failedAttempts"`
	CreatedAt       time.Time         `json:"createdAt"`
	CreatedBy       string            `json:"createdBy,omitempty"` // the user who made it; "" once deleted
	File            fileRef           `json:"file"`                // the first of its files
	Files           []fileRef         `json:"files"`               // every file it shares, in order
}

// fileRef is a file a share shares.
type fileRef struct {
	ID        string        `json:"id"`
	Path      string        `json:"path"`
	Size      int64         `json:"size"`
	Origin    domain.Origin `json:"origin"`
	MissingAt *time.Time    `json:"missingAt,omitempty"`
}

func refFile(f domain.File) fileRef {
	return fileRef{ID: f.ID, Path: f.Path, Size: f.Size, Origin: f.Origin, MissingAt: f.MissingAt}
}

func viewShare(sh domain.Share, url string, now time.Time) shareView {
	v := shareView{ID: sh.ID, URL: url, Name: sh.Name(), DisplayName: sh.DisplayName, State: sh.State(now),
		EndReason: sh.Reason(now), Downloads: sh.Downloads, MaxDownloads: sh.MaxDownloads, Password: sh.PasswordHash != "",
		ExpiresAt: sh.ExpiresAt, EndedAt: sh.EndedAt, DeleteFileOnEnd: sh.DeleteFileOnEnd, FailedAttempts: sh.FailedAttempts,
		CreatedAt: sh.CreatedAt, CreatedBy: sh.CreatedBy, File: refFile(sh.File), Files: make([]fileRef, len(sh.Files))}
	for i, f := range sh.Files {
		v.Files[i] = refFile(f)
	}
	if v.EndedAt == nil && v.State == domain.StateEnded { // past its end, not swept yet
		v.EndedAt = &v.ExpiresAt
	}
	return v
}

func (a *API) mountShares(mux *http.ServeMux, sh *shares.Service) {
	mux.HandleFunc("POST /api/v1/shares", func(w http.ResponseWriter, r *http.Request) {
		var n shares.New
		// Room for 10 000 file ids.
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&n); err != nil {
			a.fail(w, fmt.Errorf("%w: %w", domain.ErrInvalid, err))
			return
		}
		s, err := sh.Create(r.Context(), a.owner(r), n)
		if err != nil {
			a.fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, viewShare(s, sh.URL(s.ID), sh.Now()))
	})
	mux.HandleFunc("GET /api/v1/shares", func(w http.ResponseWriter, r *http.Request) {
		filter := shares.Filter(r.URL.Query().Get("state"))
		switch filter {
		case "":
			filter = shares.FilterAll
		case shares.FilterActive, shares.FilterEnded, shares.FilterAll:
		default:
			a.fail(w, fmt.Errorf("%w: state is active, ended or all", domain.ErrInvalid))
			return
		}
		list, err := sh.List(r.Context(), filter)
		if err != nil {
			a.fail(w, err)
			return
		}
		now, out := sh.Now(), make([]shareView, len(list))
		for i, s := range list {
			out[i] = viewShare(s, sh.URL(s.ID), now)
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("GET /api/v1/shares/{id}/password", func(w http.ResponseWriter, r *http.Request) {
		p, err := sh.Password(r.Context(), r.PathValue("id"), a.owner(r))
		w.Header().Set("Cache-Control", "no-store")
		a.reply(w, http.StatusOK, map[string]string{"password": p}, err)
	})
	mux.HandleFunc("DELETE /api/v1/shares/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, sh.Revoke(r.Context(), r.PathValue("id")))
	})
}
