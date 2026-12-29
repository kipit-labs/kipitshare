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
	ID               string            `json:"id"`
	URL              string            `json:"url"`
	Name             string            `json:"name"` // what the recipient sees
	DisplayName      string            `json:"displayName"`
	State            domain.ShareState `json:"state"`
	EndReason        domain.EndReason  `json:"endReason,omitempty"`
	Downloads        int               `json:"downloads"`
	MaxDownloads     *int              `json:"maxDownloads"`
	Password         bool              `json:"password"`
	ExpiresAt        time.Time         `json:"expiresAt"`
	EndedAt          *time.Time        `json:"endedAt,omitempty"`
	DeleteFileOnEnd  bool              `json:"deleteFileOnEnd"`
	NotifyOnDownload bool              `json:"notifyOnDownload"` // its creator gets an email at each finished download
	FailedAttempts   int               `json:"failedAttempts"`
	CreatedAt        time.Time         `json:"createdAt"`
	CreatedBy        string            `json:"createdBy,omitempty"` // the user who made it; "" once deleted
	File             fileRef           `json:"file"`                // the first of its files
	Files            []fileRef         `json:"files"`               // every file it shares, in order, with its downloads
	Recap            recap             `json:"recap"`
}

// recap is what a share's recipients did with it.
type recap struct {
	Visits      int        `json:"visits"`      // download sessions opened
	BytesSent   int64      `json:"bytesSent"`   // what its files sent, parts sent again included
	SendingMs   int64      `json:"sendingMs"`   // how long its sessions were sending
	Speed       int64      `json:"speed"`       // bytes a second while sending: BytesSent over the sending time; 0 before any
	LastSentAt  *time.Time `json:"lastSentAt"`  // when it last sent a file
	Downloading int        `json:"downloading"` // requests sending its files now
}

// fileRef is a file a share shares.
type fileRef struct {
	ID        string        `json:"id"`
	Path      string        `json:"path"`
	Size      int64         `json:"size"`
	Origin    domain.Origin `json:"origin"`
	MissingAt *time.Time    `json:"missingAt,omitempty"`
	Downloads int           `json:"downloads"` // whole downloads of it through this share
}

func refFile(f domain.File) fileRef {
	return fileRef{ID: f.ID, Path: f.Path, Size: f.Size, Origin: f.Origin, MissingAt: f.MissingAt}
}

// viewShare is sh as the API gives it; downloading its requests sending a file now.
func viewShare(sh domain.Share, url string, now time.Time, downloading int) shareView {
	v := shareView{ID: sh.ID, URL: url, Name: sh.Name(), DisplayName: sh.DisplayName, State: sh.State(now),
		EndReason: sh.Reason(now), Downloads: sh.Downloads, MaxDownloads: sh.MaxDownloads, Password: sh.PasswordHash != "",
		ExpiresAt: sh.ExpiresAt, EndedAt: sh.EndedAt, DeleteFileOnEnd: sh.DeleteFileOnEnd,
		NotifyOnDownload: sh.NotifyOnDownload, FailedAttempts: sh.FailedAttempts,
		CreatedAt: sh.CreatedAt, CreatedBy: sh.CreatedBy, File: refFile(sh.File), Files: make([]fileRef, len(sh.Files))}
	for i, f := range sh.Files {
		v.Files[i] = refFile(f)
		if i < len(sh.FileDownloads) {
			v.Files[i].Downloads = sh.FileDownloads[i]
		}
	}
	if len(v.Files) > 0 {
		v.File.Downloads = v.Files[0].Downloads
	}
	v.Recap = recap{Visits: sh.Visits, BytesSent: sh.BytesSent, SendingMs: sh.Sending.Milliseconds(), LastSentAt: sh.LastSentAt, Downloading: downloading}
	if ms := sh.Sending.Milliseconds(); ms > 0 {
		v.Recap.Speed = sh.BytesSent * 1000 / ms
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
		writeJSON(w, http.StatusCreated, viewShare(s, sh.URL(s.ID), sh.Now(), 0))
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
		now, serving, out := sh.Now(), sh.Serving(), make([]shareView, len(list))
		for i, s := range list {
			out[i] = viewShare(s, sh.URL(s.ID), now, serving[s.ID])
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("GET /api/v1/shares/{id}/password", func(w http.ResponseWriter, r *http.Request) {
		p, err := sh.Password(r.Context(), r.PathValue("id"), a.owner(r))
		w.Header().Set("Cache-Control", "no-store")
		a.reply(w, http.StatusOK, map[string]string{"password": p}, err)
	})
	mux.HandleFunc("PATCH /api/v1/shares/{id}", func(w http.ResponseWriter, r *http.Request) {
		var e shares.Edit
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&e); err != nil {
			a.fail(w, fmt.Errorf("%w: %w", domain.ErrInvalid, err))
			return
		}
		s, err := sh.Edit(r.Context(), r.PathValue("id"), a.owner(r), e)
		if err != nil {
			a.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, viewShare(s, sh.URL(s.ID), sh.Now(), sh.Serving()[s.ID]))
	})
	mux.HandleFunc("DELETE /api/v1/shares/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, sh.Revoke(r.Context(), r.PathValue("id")))
	})
}
