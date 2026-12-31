package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"sync/atomic"
	"syscall/js"
	"time"

	"github.com/kipit-labs/kipitshare/internal/config"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/sqlite"
)

// The website's demo: this server built for the browser (make demo), its database and its files in the tab's memory.
// It answers the requests web/src/demo hands it instead of listening.

func init() { demo = serveDemo }

// demoClock is some time ago while the demo's past is entered, then now.
type demoClock struct{ ago atomic.Int64 }

func (c *demoClock) Now() time.Time { return time.Now().UTC().Add(-time.Duration(c.ago.Load())) }

// serveDemo calls the page's kipitReady(handle, moveTo) once it can answer. handle(method, url, headers, body) is a
// promise of {status, headers, body}, its body a Blob; moveTo(ms) sets the clock that long ago, and is a promise kept
// once the library and the shares have caught up. The page's own address and settings are in the environment.
func serveDemo() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Version = version
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	ctx := context.Background()
	st, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	clock := &demoClock{}
	app, err := wire(ctx, cfg, st, log, clock)
	if err != nil {
		return err
	}
	// The browser keeps no cookie of an answer made by a page.
	jar, err := cookiejar.New(nil)
	if err != nil {
		return err
	}
	handle := promise(func(args []js.Value) (js.Value, error) { return answer(ctx, app.both, jar, args) })
	moveTo := promise(func(args []js.Value) (js.Value, error) {
		clock.ago.Store(int64(args[0].Float() * float64(time.Millisecond)))
		return js.Undefined(), errors.Join(app.scan(ctx), app.sweep(ctx))
	})
	js.Global().Call("kipitReady", handle, moveTo)
	select {}
}

// promise is f as a JavaScript function giving a promise of its result.
func promise(f func(args []js.Value) (js.Value, error)) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any {
		var start js.Func
		start = js.FuncOf(func(_ js.Value, settle []js.Value) any {
			go func() {
				defer start.Release()
				res, err := f(args)
				if err != nil {
					settle[1].Invoke(err.Error())
					return
				}
				settle[0].Invoke(res)
			}()
			return nil
		})
		return js.Global().Get("Promise").New(start)
	})
}

// recorder keeps the body in the page's memory as it is written: Go's own never shrinks, and a file is sent whole.
type recorder struct {
	*httptest.ResponseRecorder
	parts js.Value // an array of Uint8Array
}

func (r recorder) Write(b []byte) (int, error) {
	r.WriteHeader(http.StatusOK) // the first one counts
	part := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(part, b)
	r.parts.Call("push", part)
	return len(b), nil
}

func (r recorder) WriteString(s string) (int, error) { return r.Write([]byte(s)) }

func answer(ctx context.Context, h http.Handler, jar http.CookieJar, args []js.Value) (js.Value, error) {
	u, err := url.Parse(args[1].String())
	if err != nil {
		return js.Value{}, err
	}
	body := make([]byte, args[3].Length())
	js.CopyBytesToGo(body, args[3])
	req := httptest.NewRequestWithContext(ctx, args[0].String(), u.String(), bytes.NewReader(body))
	for i := range args[2].Length() {
		req.Header.Add(args[2].Index(i).Index(0).String(), args[2].Index(i).Index(1).String())
	}
	req.Header.Set("Origin", u.Scheme+"://"+u.Host)
	for _, c := range jar.Cookies(u) {
		req.AddCookie(c)
	}
	rec := recorder{httptest.NewRecorder(), js.Global().Get("Array").New()}
	h.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	jar.SetCookies(u, res.Cookies())
	res.Header.Del("Set-Cookie")

	headers := []any{}
	for k, vs := range res.Header {
		for _, v := range vs {
			headers = append(headers, []any{k, v})
		}
	}
	return js.ValueOf(map[string]any{"status": res.StatusCode, "headers": headers, "body": js.Global().Get("Blob").New(rec.parts)}), nil
}
