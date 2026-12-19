package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"golang.org/x/time/rate"
)

// application adds process-local admission without replacing the SDK's shared
// weighted upstream budget. It is deliberately a single-process baseline.
type application struct {
	ready       *atomic.Bool
	active      chan struct{}
	ingress     *rate.Limiter
	handler     http.Handler
	stopWorkers context.CancelFunc
}

func newApplication(a api) *application {
	root, stop := context.WithCancel(context.Background())
	streamDone := make(chan struct{})
	service := &marketStreamService{history: a.history, root: root, slots: make(chan struct{}, 16)}
	if !a.fixture {
		stream, err := hip4.NewMarketStream(hip4.MarketStreamConfig{})
		if err == nil {
			service.stream = sharedMarketFeed{stream}
			go func() {
				defer close(streamDone)
				defer stream.Close()
				if err := stream.Run(root); err != nil && root.Err() == nil {
					slog.Error("market_stream_stopped", "error", err)
				}
			}()
		} else {
			close(streamDone)
		}
	} else {
		close(streamDone)
	}
	a.marketStream = service
	intelligenceDone := make(chan struct{})
	if a.intelligence != nil {
		go func(scanAPI api) { defer close(intelligenceDone); scanAPI.intelligence.run(root, scanAPI) }(a)
	} else {
		close(intelligenceDone)
	}
	ops := newOperations(slog.Default())
	a.nativeHistoryCache = ops.cache
	go ops.report(root, a)
	return &application{ready: &ops.ready, active: ops.active, ingress: ops.limiter, handler: ops.handler(root, a), stopWorkers: func() { stop(); <-streamDone; <-intelligenceDone }}
}
func apiError(w http.ResponseWriter, status int, message string) {
	jsonError(w, status, message)
}
func (a *application) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.handler.ServeHTTP(w, r)
}
func serveHTTP(ctx context.Context, server *http.Server, listener net.Listener, app *application) error {
	defer app.stopWorkers()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case e := <-done:
		if errors.Is(e, http.ErrServerClosed) {
			return nil
		}
		return e
	case <-ctx.Done():
		app.ready.Store(false)
		app.stopWorkers()
		drain, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if e := server.Shutdown(drain); e != nil {
			server.Close()
			return e
		}
		return nil
	}
}
