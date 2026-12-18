package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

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
	ops := newOperations(slog.Default())
	return &application{ready: &ops.ready, active: ops.active, ingress: ops.limiter, handler: ops.handler(root, a), stopWorkers: stop}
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
