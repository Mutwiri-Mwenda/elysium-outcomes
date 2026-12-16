package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

func TestApplicationBoundaries(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/healthz", 200}, {"GET", "/readyz", 200}, {"POST", "/api/status", 405}, {"GET", "/api/status?network=other", 400}, {"GET", "/api/status?network=mainnet&network=testnet", 400}, {"GET", "/api/status?unknown=x", 400}, {"GET", "/api/status?network=%XX", 400}, {"GET", "/unrelated", 404},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			app := newApplication(api{})
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" || !json.Valid(w.Body.Bytes()) {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	app := newApplication(api{})
	app.ready.Store(false)
	for _, path := range []string{"/readyz", "/api/status"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 503 {
			t.Fatal(w.Code)
		}
	}
	app = newApplication(api{})
	for range cap(app.active) {
		app.active <- struct{}{}
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/api/status", nil))
	if w.Code != 503 {
		t.Fatal("unbounded caller work", w.Code)
	}
	app = newApplication(api{})
	for range 20 {
		app.ingress.Allow()
	}
	w = httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/api/status", nil))
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatal("ingress budget", w.Code)
	}
}
func TestGracefulShutdown(t *testing.T) {
	app := newApplication(api{})
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := &http.Server{Handler: app}
	done := make(chan error, 1)
	go func() { done <- serveHTTP(ctx, server, listener, app) }()
	response, e := http.Get("http://" + listener.Addr().String() + "/healthz")
	if e != nil {
		t.Fatal(e)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal(response.StatusCode)
	}
	cancel()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown did not finish")
	}
	if app.ready.Load() {
		t.Fatal("shutdown retained readiness")
	}
}
func TestMarketProtocolLabelsAndProvenance(t *testing.T) {
	raw := `{"outcomes":[{"outcome":9007199254740993,"name":"template:futureMarket","description":"unknown:value|participant:Original:Text","sideSpecs":[{"name":"template:Yes"},{"name":"Unrecognized direction"}]}]}`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(raw)) }))
	defer upstream.Close()
	client, e := hip4.NewClient(hip4.Config{Network: hip4.Testnet, BaseURL: upstream.URL})
	if e != nil {
		t.Fatal(e)
	}
	app := newApplication(api{clients: map[hip4.Network]*hip4.Client{hip4.Testnet: client}, fixture: true})
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/api/markets?network=testnet", nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var body struct {
		Network    string
		Mode       string
		ObservedAt *string
		Data       []market
	}
	if json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Network != "testnet" || body.Mode != "fixture" || body.ObservedAt != nil || len(body.Data) != 1 {
		t.Fatal(w.Body.String())
	}
	m := body.Data[0]
	if m.ID != "9007199254740993" || m.Name != "template:futureMarket" || m.Description != "unknown:value|participant:Original:Text" || m.Sides[0] != "template:Yes" || m.Sides[1] != "Unrecognized direction" {
		t.Fatal(m)
	}
	for _, path := range []string{"/api/markets/01/book/0?network=testnet", "/api/markets/1/book/00?network=testnet", "/api/markets/1/settlement/extra?network=testnet"} {
		w = httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code < 400 {
			t.Fatal("noncanonical route admitted", path)
		}
	}
}
func TestSanitizedSourceFailure(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`private provider diagnostic`)) }))
	defer upstream.Close()
	client, e := hip4.NewClient(hip4.Config{Network: hip4.Mainnet, BaseURL: upstream.URL})
	if e != nil {
		t.Fatal(e)
	}
	app := newApplication(api{clients: map[hip4.Network]*hip4.Client{hip4.Mainnet: client}})
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/api/markets?network=mainnet", nil))
	if w.Code != 502 || strings.Contains(w.Body.String(), "private") || !json.Valid(w.Body.Bytes()) {
		t.Fatal(w.Code, w.Body.String())
	}
}
