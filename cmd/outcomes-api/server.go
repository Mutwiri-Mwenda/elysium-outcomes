package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

// application adds process-local admission without replacing the SDK's shared
// weighted upstream budget. It is deliberately a single-process baseline.
type application struct {
	api     api
	ready   atomic.Bool
	active  chan struct{}
	ingress *rate.Limiter
}

func newApplication(a api) *application {
	app := &application{api: a, active: make(chan struct{}, 32), ingress: rate.NewLimiter(10, 20)}
	app.ready.Store(true)
	return app
}
func apiError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}
func (a *application) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != "GET" {
		w.Header().Set("Allow", "GET")
		apiError(w, 405, "GET required")
		return
	}
	switch r.URL.Path {
	case "/healthz":
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("{\"status\":\"ok\"}\n"))
		return
	case "/readyz":
		if !a.ready.Load() {
			apiError(w, 503, "Service not ready")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("{\"status\":\"ready\"}\n"))
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		apiError(w, 404, "Not found")
		return
	}
	if !a.ready.Load() {
		apiError(w, 503, "Service draining")
		return
	}
	if !a.ingress.Allow() {
		w.Header().Set("Retry-After", "1")
		apiError(w, 429, "Request budget exceeded")
		return
	}
	select {
	case a.active <- struct{}{}:
		defer func() { <-a.active }()
	default:
		apiError(w, 503, "Request capacity reached")
		return
	}
	if len(r.URL.RawQuery) > 64 || len(r.URL.Path) > 256 {
		apiError(w, 400, "Invalid query or path")
		return
	}
	query, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		apiError(w, 400, "Invalid query")
		return
	}
	for key, values := range query {
		if key != "network" || len(values) != 1 {
			apiError(w, 400, "Invalid query")
			return
		}
	}
	network := query.Get("network")
	if network != "" && network != "mainnet" && network != "testnet" {
		apiError(w, 400, "Invalid network")
		return
	}
	a.api.serve(w, r)
}
func serveHTTP(ctx context.Context, server *http.Server, listener net.Listener, app *application) error {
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
		drain, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if e := server.Shutdown(drain); e != nil {
			server.Close()
			return e
		}
		return nil
	}
}
