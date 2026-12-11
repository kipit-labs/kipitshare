package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
)

// downloadCookie holds a download session's token, scoped to its share's path.
const downloadCookie = "kipitshare_download"

// Public serves the recipients: a share's page, what it shows, the unlock and the file. It lists and names nothing:
// every share it can't serve is the same 404.
type Public struct {
	sh     *shares.Service
	secure bool // cookies Secure: the public URL is https
	log    *slog.Logger
}

func NewPublic(sh *shares.Service, secure bool, log *slog.Logger) *Public {
	return &Public{sh: sh, secure: secure, log: log}
}

// Mount puts the public routes on mux; page serves the download page and its assets, the rest of /d/.
func (p *Public) Mount(mux *http.ServeMux, page http.Handler) {
	mux.HandleFunc("GET /d/{id}/info", func(w http.ResponseWriter, r *http.Request) {
		info, err := p.sh.Info(r.Context(), r.PathValue("id"), token(r))
		p.reply(w, info, err)
	})
	mux.HandleFunc("POST /d/{id}/unlock", p.unlock)
	mux.HandleFunc("GET /d/{id}/file", p.file)      // HEAD too
	mux.HandleFunc("GET /d/{id}/files/{n}", p.file) // one file of a share of several
	mux.Handle("/d/", page)
}

// Found is whether the page at r, /d/{id}, has a share to show.
func (p *Public) Found(r *http.Request) bool {
	id := strings.TrimPrefix(r.URL.Path, "/d/")
	return id != "" && !strings.Contains(id, "/") && p.sh.Found(r.Context(), id, token(r))
}

func token(r *http.Request) string {
	c, err := r.Cookie(downloadCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// clientIP is the request's client, which RealIP may have set without a port.
func clientIP(r *http.Request) string {
	if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return ap.Addr().Unmap().String()
	}
	return r.RemoteAddr
}

func (p *Public) reply(w http.ResponseWriter, v any, err error) {
	if err != nil {
		p.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, v)
}

func (p *Public) fail(w http.ResponseWriter, err error) {
	var ce *domain.Error
	if errors.As(err, &ce) {
		switch {
		case ce.Params["retry_after"] != nil:
			w.Header().Set("Retry-After", fmt.Sprint(ce.Params["retry_after"]))
		case ce.Code == shares.ErrBusy.Code:
			w.Header().Set("Retry-After", "1")
		}
	}
	fail(p.log, w, err)
}

func (p *Public) unlock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	// No body is no password: curl's recipe for a share without one.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		p.fail(w, fmt.Errorf("%w: %w", domain.ErrInvalid, err))
		return
	}
	id := r.PathValue("id")
	tok, err := p.sh.Unlock(r.Context(), id, body.Password, token(r), clientIP(r))
	if err != nil {
		p.fail(w, err)
		return
	}
	// The browser keeps it 48 h, the session's longest life; the server ends it 6 h after its last request.
	http.SetCookie(w, &http.Cookie{Name: downloadCookie, Value: tok, Path: "/d/" + id, MaxAge: 48 * 3600, HttpOnly: true,
		Secure: p.secure, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (p *Public) file(w http.ResponseWriter, r *http.Request) {
	id, n := r.PathValue("id"), shares.All
	if v := r.PathValue("n"); v != "" {
		var err error
		if n, err = strconv.Atoi(v); err != nil || n < 0 {
			n = math.MaxInt // no such file: the share's 404, once its session is checked
		}
	}
	d, err := p.sh.Open(r.Context(), id, n, token(r))
	switch {
	case errors.Is(err, shares.ErrNoSession):
		http.Redirect(w, r, "/d/"+url.PathEscape(id), http.StatusSeeOther)
		return
	case err != nil:
		p.fail(w, err)
		return
	}
	defer d.Close()
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream") // no sniffing: ServeContent would read the file's start
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": d.Name})
	if disposition == "" {
		disposition = "attachment"
	}
	h.Set("Content-Disposition", disposition)
	h.Set("Cache-Control", "private, no-store")
	h.Set("ETag", fmt.Sprintf(`"%x-%x"`, d.Size, d.ModTime.UnixNano()))
	c := &counter{ResponseWriter: w}
	http.ServeContent(c, r, "", d.ModTime, d.Content)
	start, end := c.span(r.Method)
	if _, err := p.sh.Sent(context.WithoutCancel(r.Context()), d, clientIP(r), start, end, c.n); err != nil {
		p.log.Error("recording a download", "share", id, "err", err)
	}
}

// counter is a ResponseWriter that keeps the status and counts the body bytes written. It passes ReadFrom on, so a
// file still goes out by sendfile.
type counter struct {
	http.ResponseWriter
	status int
	n      int64
}

func (c *counter) WriteHeader(status int) {
	if c.status == 0 {
		c.status = status
	}
	c.ResponseWriter.WriteHeader(status)
}

func (c *counter) Write(b []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	n, err := c.ResponseWriter.Write(b)
	c.n += int64(n)
	return n, err
}

func (c *counter) ReadFrom(r io.Reader) (int64, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	var n int64
	var err error
	if rf, ok := c.ResponseWriter.(io.ReaderFrom); ok {
		n, err = rf.ReadFrom(r)
	} else {
		n, err = io.Copy(c.ResponseWriter, r)
	}
	c.n += n
	return n, err
}

func (c *counter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// span is the part of the file the response sent, [start, end): from where it began to as far as it got, cut short
// or not. Nothing (end == start) for a HEAD, an error or a multipart answer (several ranges in one request: download
// managers ask one range a request).
func (c *counter) span(method string) (start, end int64) {
	switch {
	case method != http.MethodGet:
		return 0, 0
	case c.status == http.StatusOK:
		return 0, c.n
	case c.status == http.StatusPartialContent:
		var last, total int64
		if _, err := fmt.Sscanf(c.Header().Get("Content-Range"), "bytes %d-%d/%d", &start, &last, &total); err != nil {
			return 0, 0
		}
		return start, start + min(c.n, last-start+1)
	}
	return 0, 0
}
