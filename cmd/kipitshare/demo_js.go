package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync/atomic"
	"syscall/js"
	"time"

	"github.com/kipit-labs/kipitidy/demo"
	"github.com/kipit-labs/kipitshare/internal/config"
	"github.com/kipit-labs/kipitshare/internal/infrastructure/sqlite"
)

// The website's demo: this server built for the browser (make demo), its database and its files in the tab's memory.
// It answers the requests web/src/demo hands it instead of listening.

func init() { serveDemo = runDemo }

// demoClock is some time ago while the demo's past is entered, then now.
type demoClock struct{ ago atomic.Int64 }

func (c *demoClock) Now() time.Time { return time.Now().UTC().Add(-time.Duration(c.ago.Load())) }

// runDemo gives the page moveTo(ms) too: it sets the clock that long ago, and is a promise kept once the library and the
// shares have caught up. The page's own address and settings are in the environment.
func runDemo() error {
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
	moveTo := demo.Promise(func(args []js.Value) (any, error) {
		clock.ago.Store(int64(args[0].Float() * float64(time.Millisecond)))
		return nil, errors.Join(app.scan(ctx), app.sweep(ctx))
	})
	demo.Serve(ctx, app.both, moveTo)
	return nil
}
