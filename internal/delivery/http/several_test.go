package http

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitshare/internal/domain"
	"github.com/kipit-labs/kipitshare/internal/usecase/shares"
)

// dropFile puts a file holding body at path in a's library, as a copy into the volume would, and lists it.
func dropFile(t *testing.T, a *API, path, body string) domain.File {
	t.Helper()
	w := env(a)
	p := filepath.Join(w.dir, "library", filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(p)
	f := domain.File{ID: strings.ToUpper(strings.NewReplacer("/", "", ".", "", " ", "").Replace(path)), Path: path, Size: st.Size(),
		MTime: st.ModTime(), Origin: domain.OriginDrop, CreatedAt: w.clock.Now()}
	if err := w.st.AddFile(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	return f
}

// A share of several files, picked one by one or as a folder of the library, through the API.
func TestSeveralFilesAPI(t *testing.T) {
	a := newAPI(t)
	ana := member(t, a, "ana@b.c", "Ana")
	one := dropFile(t, a, "Trip/day1/a.jpg", "aaa")
	two := dropFile(t, a, "Trip/day2/b.jpg", "bbbb")
	dropFile(t, a, "Trips/c.jpg", "c") // beside the folder, not in it
	up := putFile(t, a, "song.mp3", "ss")

	for body, field := range map[string]string{
		`{"fileId":"` + up.ID + `","fileIds":["` + one.ID + `"],"expiresIn":3600}`: "fileId",
		`{"fileId":"` + up.ID + `","folder":"Trip","expiresIn":3600}`:              "fileId",
		`{"fileIds":[],"expiresIn":3600}`:                                          "fileId",
		`{"fileIds":["` + one.ID + `","` + one.ID + `"],"expiresIn":3600}`:         "fileIds",
		`{"fileIds":["` + one.ID + `","nope"],"expiresIn":3600}`:                   "fileIds",
		`{"folder":"Nowhere","expiresIn":3600}`:                                    "folder",
		`{"folder":"Tri","expiresIn":3600}`:                                        "folder",
	} {
		w := do(a, "POST", "/api/v1/shares", body, ana, "")
		var e apiError
		_ = json.Unmarshal(w.Body.Bytes(), &e)
		if w.Code != http.StatusBadRequest || e.Code != "invalid_share" || e.Params["field"] != field {
			t.Errorf("%s: %d %s, want invalid %s", body, w.Code, w.Body, field)
		}
	}

	w := do(a, "POST", "/api/v1/shares", `{"folder":"/Trip/","expiresIn":86400}`, ana, "")
	var v shareView
	if err := json.Unmarshal(w.Body.Bytes(), &v); w.Code != http.StatusCreated || err != nil {
		t.Fatalf("folder: %d %s", w.Code, w.Body)
	}
	if v.Name != "Trip" || v.File.ID != one.ID || len(v.Files) != 2 || v.Files[1].ID != two.ID || v.DeleteFileOnEnd {
		t.Errorf("folder share: %s", w.Body)
	}

	// Picked: in the order given; named after the folder they share, else the first file.
	w = do(a, "POST", "/api/v1/shares", `{"fileIds":["`+up.ID+`","`+two.ID+`"],"expiresIn":86400}`, ana, "")
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if w.Code != http.StatusCreated || v.Name != "song" || v.Files[0].ID != up.ID || v.Files[1].Path != "Trip/day2/b.jpg" ||
		!v.DeleteFileOnEnd {
		t.Errorf("picked: %d %s", w.Code, w.Body)
	}
	w = do(a, "POST", "/api/v1/shares", `{"fileIds":["`+two.ID+`","`+one.ID+`"],"expiresIn":86400,"displayName":"Mine"}`, ana, "")
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if w.Code != http.StatusCreated || v.Name != "Mine" || v.Files[0].ID != two.ID {
		t.Errorf("named: %d %s", w.Code, w.Body)
	}
	if l := listShares(t, a, ana, "active"); len(l) != 3 || len(l[0].Files) != 2 {
		t.Errorf("listed: %+v", l)
	}
	if f := byPath(listFiles(t, a, ana), "Trip/day2/b.jpg"); f.Shares != 3 {
		t.Errorf("a file in three shares: %+v", f)
	}

	// Deleting one of its files ends the share.
	if w := do(a, "DELETE", "/api/v1/files/"+one.ID, "", ana, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", w.Code)
	}
	if s := byID(listShares(t, a, ana, "ended"), v.ID); s.EndReason != "file_deleted" {
		t.Errorf("after deleting a file of it: %+v", s)
	}
}

func byPath(files []domain.File, p string) domain.File {
	for _, f := range files {
		if f.Path == p {
			return f
		}
	}
	return domain.File{}
}

// A recipient of several files: the count before unlocking, the list after; the archive in one go and resumed, or
// each file alone; one download counted.
func TestSeveralFilesDownload(t *testing.T) {
	a := newAPI(t)
	one := dropFile(t, a, "Trip/day1/a.jpg", "aaa")
	two := dropFile(t, a, "Trip/day2/b.jpg", "bbbb")
	sh := newShare(t, a, "", func(n *shares.New) { n.FileID, n.FileIDs, n.Password = "", []string{one.ID, two.ID}, "pw" })
	d := "/d/" + sh.ID

	rc := newRecipient(a, "198.51.100.7")
	var info shares.Info
	_ = json.Unmarshal(rc.get(d+"/info", "").Body.Bytes(), &info)
	if info.Name != "Trip" || info.Size != 7 || info.Count != 2 || info.Files != nil {
		t.Errorf("info before unlocking: %+v", info)
	}
	if w := rc.get(d+"/files/1", ""); w.Code != http.StatusSeeOther {
		t.Errorf("a file before unlocking: %d", w.Code)
	}
	if w := rc.unlock(sh.ID, "pw"); w.Code != http.StatusNoContent {
		t.Fatalf("unlock: %d", w.Code)
	}
	info = shares.Info{}
	_ = json.Unmarshal(rc.get(d+"/info", "").Body.Bytes(), &info)
	if len(info.Files) != 2 || info.Files[0] != (shares.Entry{Name: "day1/a.jpg", Size: 3}) || info.Files[1].Name != "day2/b.jpg" {
		t.Errorf("info unlocked: %+v", info)
	}

	w := rc.get(d+"/file", "")
	body := w.Body.Bytes()
	if w.Code != http.StatusOK || w.Header().Get("Content-Disposition") != `attachment; filename=Trip.tar` ||
		w.Header().Get("Content-Length") != "3072" || len(body) != 3072 {
		t.Fatalf("archive: %d %v %d bytes", w.Code, w.Header(), len(body))
	}
	tr := tar.NewReader(bytes.NewReader(body))
	for _, want := range []string{"Trip/day1/a.jpg:aaa", "Trip/day2/b.jpg:bbbb"} {
		h, err := tr.Next()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		if h.Name+":"+string(b) != want {
			t.Errorf("entry %s:%s, want %s", h.Name, b, want)
		}
	}
	if n := getShare(t, a, sh.ID).Downloads; n != 1 {
		t.Errorf("downloads after the archive: %d", n)
	}

	w = rc.do("GET", d+"/file", "", map[string]string{"Range": "bytes=1000-", "If-Range": w.Header().Get("ETag")})
	if w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), body[1000:]) {
		t.Errorf("archive resumed: %d, %d bytes", w.Code, w.Body.Len())
	}
	w = rc.get(d+"/files/1", "")
	if w.Code != http.StatusOK || w.Body.String() != "bbbb" || w.Header().Get("Content-Disposition") != "attachment; filename=b.jpg" {
		t.Errorf("file 1: %d %s %v", w.Code, w.Body, w.Header())
	}
	if n := getShare(t, a, sh.ID).Downloads; n != 1 {
		t.Errorf("downloads after a file too: %d", n)
	}
	for _, p := range []string{"/files/2", "/files/-1", "/files/x"} {
		if w := rc.get(d+p, ""); w.Code != http.StatusNotFound || code(t, w) != "not_found" {
			t.Errorf("%s: %d %s", p, w.Code, w.Body)
		}
	}

	// A file of it gone from the volume: the share's 404, like any share that can't be served.
	if err := env(a).st.SetMissing(context.Background(), two.ID, new(env(a).clock.Now())); err != nil {
		t.Fatal(err)
	}
	if w := rc.get(d+"/files/0", ""); w.Code != http.StatusNotFound {
		t.Errorf("a file missing: %d", w.Code)
	}
}

// TestArchiveHeap sends an archive of two sparse 512 MB files: the heap stays within the design's 8 MiB.
func TestArchiveHeap(t *testing.T) {
	a := newAPI(t)
	w := env(a)
	var ids []string
	for _, name := range []string{"X", "Y"} {
		p := filepath.Join(w.dir, "library", name)
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(p, 512<<20); err != nil {
			t.Fatal(err)
		}
		f := domain.File{ID: name, Path: name, Size: 512 << 20, MTime: w.clock.Now(), Origin: domain.OriginDrop, CreatedAt: w.clock.Now()}
		if err := w.st.AddFile(context.Background(), f); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, f.ID)
	}
	sh := newShare(t, a, "", func(n *shares.New) { n.FileID, n.FileIDs = "", ids })
	tok := newRecipient(a, "198.51.100.7").unlock(sh.ID, "").Result().Cookies()[0].Value

	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	base := m.HeapAlloc
	r := httptest.NewRequest("GET", "/d/"+sh.ID+"/file", nil)
	r.AddCookie(&http.Cookie{Name: downloadCookie, Value: tok})
	sink := &heapSink{header: http.Header{}}
	w.pub.ServeHTTP(sink, r)
	if sink.n != 1<<30+4*512 || sink.peak == 0 {
		t.Fatalf("sent %d bytes, heap sampled %d", sink.n, sink.peak)
	}
	if grew := int64(sink.peak) - int64(base); grew > 8<<20 {
		t.Errorf("heap grew %d bytes sending 1 GB", grew)
	}
}
