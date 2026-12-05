package http

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// A request the client gave up on is no server error: it isn't logged as one.
func TestFailCanceled(t *testing.T) {
	var buf bytes.Buffer
	a := &API{log: slog.New(slog.NewTextHandler(&buf, nil))}
	a.fail(httptest.NewRecorder(), fmt.Errorf("list channels: %w", context.Canceled))
	if strings.Contains(buf.String(), "level=ERROR") {
		t.Errorf("canceled request logged as an error: %s", buf.String())
	}
	a.fail(httptest.NewRecorder(), fmt.Errorf("upload: %w", io.ErrUnexpectedEOF))
	if strings.Contains(buf.String(), "level=ERROR") {
		t.Errorf("a body cut short logged as an error: %s", buf.String())
	}
	a.fail(httptest.NewRecorder(), errors.New("disk full"))
	if !strings.Contains(buf.String(), "level=ERROR") {
		t.Error("a real failure isn't logged")
	}
}

// Each kind of failure answers its status: a server too busy for it now, 503.
func TestStatus(t *testing.T) {
	for kind, want := range map[error]int{domain.ErrUnavailable: http.StatusServiceUnavailable, domain.ErrLimited: http.StatusTooManyRequests,
		domain.ErrNotFound: http.StatusNotFound, domain.ErrInvalid: http.StatusBadRequest,
		domain.ErrTooLarge: http.StatusRequestEntityTooLarge, domain.ErrNoSpace: http.StatusInsufficientStorage} {
		if got := status(kind); got != want {
			t.Errorf("%v: %d, want %d", kind, got, want)
		}
	}
}
