package http

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/library"
)

// send is do with a raw body and headers.
func send(a *API, method, path, cookie string, body io.Reader, header map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, body)
	for k, v := range header {
		r.Header.Set(k, v)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

func listFiles(t *testing.T, a *API, cookie string) []domain.File {
	t.Helper()
	w := do(a, "GET", "/api/v1/files", "", cookie, "")
	var list []domain.File
	if err := json.Unmarshal(w.Body.Bytes(), &list); w.Code != http.StatusOK || err != nil {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	return list
}

func meta(name string) string { return "filename " + base64.StdEncoding.EncodeToString([]byte(name)) }

func patch(a *API, cookie, loc string, offset int, body string) *httptest.ResponseRecorder {
	return send(a, "PATCH", loc, cookie, strings.NewReader(body), map[string]string{"Tus-Resumable": "1.0.0",
		"Content-Type": "application/offset+octet-stream", "Upload-Offset": strconv.Itoa(offset)})
}

// The tus 1.0 contract a client relies on: discovery, creation, offset, resume, completion, termination.
func TestTusContract(t *testing.T) {
	a := newAPI(t)
	ana := member(t, a, "ana@b.c", "Ana")

	w := send(a, "OPTIONS", "/api/v1/uploads", ana, nil, nil)
	if w.Code != http.StatusNoContent || w.Header().Get("Tus-Version") != "1.0.0" ||
		w.Header().Get("Tus-Extension") != "creation,termination" || w.Header().Get("Tus-Resumable") != "1.0.0" {
		t.Fatalf("options: %d %v", w.Code, w.Header())
	}

	if w := send(a, "POST", "/api/v1/uploads", ana, nil, map[string]string{"Upload-Metadata": meta("a.bin")}); w.Code != http.StatusBadRequest {
		t.Errorf("no length: %d", w.Code)
	}
	if w := send(a, "POST", "/api/v1/uploads", ana, nil, map[string]string{"Upload-Length": "5", "Upload-Metadata": meta("../a")}); code(t, w) != "invalid_name" {
		t.Errorf("bad name: %d %s", w.Code, w.Body)
	}
	if w := send(a, "POST", "/api/v1/uploads", ana, nil, map[string]string{"Upload-Length": strconv.FormatInt(1<<62, 10),
		"Upload-Metadata": meta("huge.bin")}); w.Code != http.StatusInsufficientStorage || code(t, w) != "insufficient_storage" {
		t.Errorf("no room: %d %s", w.Code, w.Body)
	}

	w = send(a, "POST", "/api/v1/uploads", ana, nil, map[string]string{"Tus-Resumable": "1.0.0", "Upload-Length": "10",
		"Upload-Metadata": meta("report.pdf") + ",filetype " + base64.StdEncoding.EncodeToString([]byte("application/pdf"))})
	loc := w.Header().Get("Location")
	if w.Code != http.StatusCreated || !strings.HasPrefix(loc, "/api/v1/uploads/") || w.Header().Get("Upload-Offset") != "0" {
		t.Fatalf("create: %d %v %s", w.Code, w.Header(), w.Body)
	}

	if w := send(a, "PATCH", loc, ana, strings.NewReader("hello"), map[string]string{"Upload-Offset": "0"}); w.Code != http.StatusUnsupportedMediaType ||
		code(t, w) != "wrong_content_type" {
		t.Errorf("wrong type: %d %s", w.Code, w.Body)
	}
	if w := patch(a, ana, loc, 0, strings.Repeat("x", 1<<20+1)); w.Code != http.StatusRequestEntityTooLarge || code(t, w) != "chunk_too_large" {
		t.Errorf("chunk too large: %d %s", w.Code, w.Body)
	}
	if w := send(a, "PATCH", loc, ana, strings.NewReader("x"), map[string]string{"Content-Type": "application/offset+octet-stream"}); w.Code != http.StatusBadRequest {
		t.Errorf("no offset: %d %s", w.Code, w.Body)
	}
	if w := patch(a, ana, loc, 0, "hello"); w.Code != http.StatusNoContent || w.Header().Get("Upload-Offset") != "5" || w.Header().Get("Kipitshare-File") != "" {
		t.Fatalf("first chunk: %d %v %s", w.Code, w.Header(), w.Body)
	}
	if w := patch(a, ana, loc, 3, "lo wo"); w.Code != http.StatusConflict || code(t, w) != "offset_mismatch" || w.Header().Get("Upload-Offset") != "5" {
		t.Errorf("wrong offset: %d %v %s", w.Code, w.Header(), w.Body)
	}

	w = send(a, "HEAD", loc, ana, nil, map[string]string{"Tus-Resumable": "1.0.0"})
	if w.Code != http.StatusOK || w.Header().Get("Upload-Offset") != "5" || w.Header().Get("Upload-Length") != "10" ||
		w.Header().Get("Kipitshare-Chunk-Max") != "1048576" {
		t.Fatalf("head: %d %v", w.Code, w.Header())
	}
	bob := member(t, a, "bob@b.c", "Bob")
	if w := send(a, "HEAD", loc, bob, nil, nil); w.Code != http.StatusNotFound {
		t.Errorf("someone else's upload: %d", w.Code)
	}
	var pending []domain.Upload
	_ = json.Unmarshal(do(a, "GET", "/api/v1/uploads", "", ana, "").Body.Bytes(), &pending)
	if len(pending) != 1 || pending[0].Name != "report.pdf" || pending[0].Offset != 5 || pending[0].Length != 10 {
		t.Errorf("pending: %+v", pending)
	}
	if w := do(a, "GET", "/api/v1/uploads", "", bob, ""); w.Body.String() != "[]\n" {
		t.Errorf("bob's uploads: %s", w.Body)
	}
	if len(listFiles(t, a, ana)) != 0 {
		t.Fatal("listed before whole")
	}

	w = patch(a, ana, loc, 5, " wrld")
	id := w.Header().Get("Kipitshare-File")
	if w.Code != http.StatusNoContent || w.Header().Get("Upload-Offset") != "10" || id == "" {
		t.Fatalf("last chunk: %d %v %s", w.Code, w.Header(), w.Body)
	}
	list := listFiles(t, a, ana)
	if len(list) != 1 || list[0].ID != id || list[0].Path != "report.pdf" || list[0].Size != 10 || list[0].Origin != domain.OriginUpload {
		t.Fatalf("files: %+v", list)
	}
	if w := send(a, "HEAD", loc, ana, nil, nil); w.Code != http.StatusNotFound {
		t.Errorf("finished upload still there: %d", w.Code)
	}

	// A second upload of the same name takes the next free one; terminated, it leaves nothing.
	w = send(a, "POST", "/api/v1/uploads", ana, nil, map[string]string{"Upload-Length": "1", "Upload-Metadata": "name " + base64.StdEncoding.EncodeToString([]byte("report.pdf"))})
	if w := patch(a, ana, w.Header().Get("Location"), 0, "!"); w.Code != http.StatusNoContent {
		t.Fatalf("second: %d %s", w.Code, w.Body)
	}
	if list := listFiles(t, a, ana); len(list) != 2 || list[0].Path != "report (2).pdf" {
		t.Errorf("collision: %+v", list)
	}
	w = send(a, "POST", "/api/v1/uploads", ana, nil, map[string]string{"Upload-Length": "4", "Upload-Metadata": meta("gone.bin")})
	loc = w.Header().Get("Location")
	patch(a, ana, loc, 0, "ab")
	if w := send(a, "DELETE", loc, ana, nil, nil); w.Code != http.StatusNoContent || w.Header().Get("Tus-Resumable") != "1.0.0" {
		t.Errorf("terminate: %d", w.Code)
	}
	if w := send(a, "HEAD", loc, ana, nil, nil); w.Code != http.StatusNotFound {
		t.Errorf("terminated upload: %d", w.Code)
	}
}

// A chunk sent without its length is cut at the chunk size: what arrived stays, the client asks for the offset.
func TestTusChunkWithoutLength(t *testing.T) {
	a := newAPI(t)
	ana := member(t, a, "ana@b.c", "Ana")
	w := send(a, "POST", "/api/v1/uploads", ana, nil, map[string]string{"Upload-Length": strconv.Itoa(2 << 20), "Upload-Metadata": meta("big.bin")})
	body := io.MultiReader(strings.NewReader(strings.Repeat("x", 1<<20+1))) // no length: chunked
	w = send(a, "PATCH", w.Header().Get("Location"), ana, body, map[string]string{"Content-Type": "application/offset+octet-stream", "Upload-Offset": "0"})
	if w.Code != http.StatusRequestEntityTooLarge || code(t, w) != "chunk_too_large" || w.Header().Get("Upload-Offset") != strconv.Itoa(1<<20) {
		t.Errorf("chunked, too large: %d %v %s", w.Code, w.Header(), w.Body)
	}
}

type cutReader struct{ left int }

func (c *cutReader) Read(p []byte) (int, error) {
	if c.left == 0 {
		return 0, io.ErrUnexpectedEOF
	}
	n := min(len(p), c.left)
	c.left -= n
	return n, nil
}

// The streaming POST: all of it lands as one file, or nothing does.
func TestStreamingPost(t *testing.T) {
	a := newAPI(t)
	ana := member(t, a, "ana@b.c", "Ana")
	if w := send(a, "POST", "/api/v1/files", ana, strings.NewReader("x"), nil); w.Code != http.StatusBadRequest || code(t, w) != "invalid_name" {
		t.Errorf("no name: %d %s", w.Code, w.Body)
	}
	if w := send(a, "POST", "/api/v1/files?name=..%2Fescape", ana, strings.NewReader("x"), nil); code(t, w) != "invalid_name" {
		t.Errorf("traversal: %d %s", w.Code, w.Body)
	}
	if w := send(a, "POST", "/api/v1/files?name=cut.bin", ana, &cutReader{left: 100_000}, nil); w.Code < 400 {
		t.Errorf("cut short: %d %s", w.Code, w.Body)
	}
	if len(listFiles(t, a, ana)) != 0 {
		t.Error("a cut upload is listed")
	}
	if pending, _ := apiLib(a).Uploads(context.Background(), ""); len(pending) != 0 {
		t.Errorf("a cut upload left an upload: %+v", pending)
	}

	w := send(a, "POST", "/api/v1/files", ana, strings.NewReader("hello"), map[string]string{"X-File-Name": "r%C3%A9sum%C3%A9.txt"})
	var f domain.File
	if err := json.Unmarshal(w.Body.Bytes(), &f); w.Code != http.StatusCreated || err != nil || f.Path != "résumé.txt" || f.Size != 5 {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	if w := do(a, "DELETE", "/api/v1/files/"+f.ID, "", ana, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w := do(a, "DELETE", "/api/v1/files/"+f.ID, "", ana, ""); w.Code != http.StatusNotFound {
		t.Errorf("deleted twice: %d", w.Code)
	}
	if len(listFiles(t, a, ana)) != 0 {
		t.Error("deleted file still listed")
	}
	// a folder holding no listed file, the root and a path out of the library are all the same 404
	for _, q := range []string{"?path=films", "?path=", "", "?path=..%2F..", "?path=%2Fetc"} {
		if w := do(a, "DELETE", "/api/v1/folders"+q, "", ana, ""); w.Code != http.StatusNotFound || code(t, w) != "not_found" {
			t.Errorf("delete folder %q: %d %s", q, w.Code, w.Body)
		}
	}
}

func apiLib(a *API) *library.Service {
	v, _ := apis.Load(a)
	return v.(wired).lib
}

func TestMetadata(t *testing.T) {
	for header, want := range map[string]string{
		"":            "",
		meta("a.txt"): "a.txt",
		"name " + base64.StdEncoding.EncodeToString([]byte("b.txt")): "b.txt",
		"filetype dGV4dA==, " + meta("c d.txt"):                      "c d.txt",
		"filename !!notbase64":                                       "",
		"is_confidential":                                            "",
	} {
		if got := metadata(header); got != want {
			t.Errorf("metadata(%q) = %q, want %q", header, got, want)
		}
	}
}

// zeros reads as an endless run of bytes, without filling them: the content never matters here.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) { return len(p), nil }

// sink is a volume whose incoming files are thrown away as they are written, sampling the heap as they grow.
type sink struct {
	size map[string]int64
	peak uint64
}

type sinkChunk struct {
	s  *sink
	id string
}

func (c sinkChunk) Write(p []byte) (int, error) {
	before := c.s.size[c.id]
	c.s.size[c.id] += int64(len(p))
	if before>>26 != c.s.size[c.id]>>26 { // every 64 MiB
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		c.s.peak = max(c.s.peak, m.HeapAlloc)
	}
	return len(p), nil
}
func (sinkChunk) Sync() error  { return nil }
func (sinkChunk) Close() error { return nil }

func (s *sink) Open(string) (domain.Content, error) { return nil, domain.ErrNotFound }
func (s *sink) Version(string) (string, error)      { return "", domain.ErrNotFound }
func (s *sink) List() ([]domain.Entry, error)       { return nil, nil }
func (s *sink) Remove(string) error                 { return nil }
func (s *sink) Prune(string) error                  { return nil }
func (s *sink) Incoming() ([]string, error)         { return nil, nil }
func (s *sink) RemoveIncoming(id string) error      { delete(s.size, id); return nil }
func (s *sink) Free() (int64, error)                { return 1 << 50, nil }
func (s *sink) CreateIncoming(id string) (domain.Chunk, error) {
	s.size[id] = 0
	return sinkChunk{s, id}, nil
}
func (s *sink) AppendIncoming(id string) (domain.Chunk, error) { return sinkChunk{s, id}, nil }
func (s *sink) IncomingSize(id string) (int64, error)          { return s.size[id], nil }
func (s *sink) Publish(id, name string) (string, error) {
	if _, ok := s.size[id]; !ok {
		return "", errors.New("no such incoming file")
	}
	return name, nil
}

// TestTransferHeap streams 1 GB through the upload handler: the heap stays within the design's 8 MiB the whole way.
func TestTransferHeap(t *testing.T) {
	v, _ := apis.Load(newAPI(t))
	vol := &sink{size: map[string]int64{}}
	a := &API{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	mux := http.NewServeMux()
	a.mountLibrary(mux, library.NewService(v.(wired).st, vol, domain.SystemClock{}, a.log), 1<<20)

	const size = 1 << 30
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	base := m.HeapAlloc
	r := httptest.NewRequest("POST", "/api/v1/files?name=big.bin", io.LimitReader(zeros{}, size))
	r.ContentLength = size
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"size":1073741824`) {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	if vol.peak == 0 {
		t.Fatal("heap never sampled")
	}
	if grew := int64(vol.peak) - int64(base); grew > 8<<20 {
		t.Errorf("heap grew %d MiB streaming 1 GB", grew>>20)
	}
}
