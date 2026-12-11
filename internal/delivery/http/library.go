package http

import (
	"encoding/base64"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/library"
)

var (
	errChunk = coded(domain.ErrTooLarge, "chunk_too_large", "a PATCH carries at most the server's chunk size")
	errType  = coded(domain.ErrInvalid, "wrong_content_type", "a PATCH is application/offset+octet-stream")
)

// coded declares one of the API's own errors.
func coded(kind error, code, msg string) *domain.Error {
	apiCodes = append(apiCodes, code)
	return &domain.Error{Kind: kind, Code: code, Msg: msg}
}

const tusVersion = "1.0.0"

// owner is who the request acts for: the API token's user, or the signed-in user.
func (a *API) owner(r *http.Request) string {
	if id, ok := r.Context().Value(tokenUser{}).(string); ok {
		return id
	}
	u, _, _ := a.acc.User(r)
	return u.ID
}

// reply answers v with status, or err; a nil v is no content.
func (a *API) reply(w http.ResponseWriter, status int, v any, err error) {
	switch {
	case err != nil:
		a.fail(w, err)
	case v == nil:
		w.WriteHeader(status)
	default:
		writeJSON(w, status, v)
	}
}

// mountLibrary serves the files and the uploads: one streaming POST for scripts, tus 1.0 (core, creation,
// termination) for browsers and resumable clients.
func (a *API) mountLibrary(mux *http.ServeMux, lib *library.Service, chunkMax int64) {
	mux.HandleFunc("GET /api/v1/files", func(w http.ResponseWriter, r *http.Request) {
		list, err := lib.List(r.Context())
		a.reply(w, http.StatusOK, nonNil(list), err)
	})
	mux.HandleFunc("POST /api/v1/files", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		if name == "" {
			name, _ = url.QueryUnescape(r.Header.Get("X-File-Name"))
		}
		f, err := lib.Put(r.Context(), name, r.ContentLength, r.Body)
		a.reply(w, http.StatusCreated, f, err)
	})
	mux.HandleFunc("DELETE /api/v1/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, lib.Delete(r.Context(), r.PathValue("id")))
	})
	// A folder of the library, ?path=films/old reels: its files and its shares go, then its folders left empty.
	mux.HandleFunc("DELETE /api/v1/folders", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, lib.DeleteFolder(r.Context(), r.URL.Query().Get("path")))
	})

	mux.HandleFunc("OPTIONS /api/v1/uploads", func(w http.ResponseWriter, _ *http.Request) {
		h := tus(w)
		h.Set("Tus-Version", tusVersion)
		h.Set("Tus-Extension", "creation,termination")
		if free, err := lib.Room(); err == nil {
			h.Set("Tus-Max-Size", strconv.FormatInt(free, 10))
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/v1/uploads", func(w http.ResponseWriter, r *http.Request) {
		list, err := lib.Uploads(r.Context(), a.owner(r))
		a.reply(w, http.StatusOK, nonNil(list), err)
	})
	mux.HandleFunc("POST /api/v1/uploads", func(w http.ResponseWriter, r *http.Request) {
		h := tus(w)
		length, err := strconv.ParseInt(r.Header.Get("Upload-Length"), 10, 64)
		if err != nil {
			a.fail(w, domain.ErrInvalid)
			return
		}
		u, err := lib.CreateUpload(r.Context(), a.owner(r), metadata(r.Header.Get("Upload-Metadata")), length)
		if err == nil {
			h.Set("Location", "/api/v1/uploads/"+u.ID)
			h.Set("Upload-Offset", "0")
		}
		a.reply(w, http.StatusCreated, u, err)
	})
	mux.HandleFunc("HEAD /api/v1/uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		h := tus(w)
		u, err := lib.Upload(r.Context(), a.owner(r), r.PathValue("id"))
		if err != nil {
			a.fail(w, err)
			return
		}
		h.Set("Upload-Offset", strconv.FormatInt(u.Offset, 10))
		h.Set("Upload-Length", strconv.FormatInt(u.Length, 10))
		// not tus: the most a PATCH may carry, so the browser client follows KIPITSHARE_CHUNK_MAX
		h.Set("Kipitshare-Chunk-Max", strconv.FormatInt(chunkMax, 10))
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("PATCH /api/v1/uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		h := tus(w)
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/offset+octet-stream" {
			w.Header().Set("Content-Type", "application/json")
			writeError(w, http.StatusUnsupportedMediaType, errType.Code, errType.Msg, nil)
			return
		}
		offset, err := strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
		if err != nil {
			a.fail(w, domain.ErrInvalid)
			return
		}
		if r.ContentLength > chunkMax {
			a.fail(w, errChunk)
			return
		}
		u, f, err := lib.Patch(r.Context(), a.owner(r), r.PathValue("id"), offset, http.MaxBytesReader(w, r.Body, chunkMax))
		if u.ID != "" {
			h.Set("Upload-Offset", strconv.FormatInt(u.Offset, 10))
		}
		if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
			err = errChunk
		}
		if f != nil {
			h.Set("Kipitshare-File", f.ID)
		}
		a.reply(w, http.StatusNoContent, nil, err)
	})
	mux.HandleFunc("DELETE /api/v1/uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		tus(w)
		a.reply(w, http.StatusNoContent, nil, lib.Terminate(r.Context(), a.owner(r), r.PathValue("id")))
	})
}

// tus marks a tus response, and gives its headers.
func tus(w http.ResponseWriter) http.Header {
	h := w.Header()
	h.Set("Tus-Resumable", tusVersion)
	return h
}

// metadata is the file name in a tus Upload-Metadata header ("filename <base64>,…"; some clients say "name"), "" when
// it has none.
func metadata(header string) string {
	pairs := map[string]string{}
	for _, pair := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(pair), " ")
		if b, err := base64.StdEncoding.DecodeString(v); err == nil {
			pairs[k] = string(b)
		}
	}
	if n := pairs["filename"]; n != "" {
		return n
	}
	return pairs["name"]
}

// nonNil is list, an empty one rather than nil, for the JSON.
func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
