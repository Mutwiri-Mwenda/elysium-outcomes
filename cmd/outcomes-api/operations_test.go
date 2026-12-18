package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

func TestAdmissionHealthAndSanitizedLogs(t *testing.T) {
	var logs bytes.Buffer
	o := newOperations(slog.New(slog.NewJSONHandler(&logs, nil)))
	o.limiter = rate.NewLimiter(0, 1)
	h := o.handler(context.Background(), api{})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/balances/private-address?network=mainnet", nil))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/status", nil))
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatal(w.Code)
	}
	for _, path := range []string{"/healthz", "/readyz"} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
	}
	if strings.Contains(logs.String(), "private-address") || strings.Contains(logs.String(), "balances") {
		t.Fatal(logs.String())
	}
	if o.rejected.Load() != 1 {
		t.Fatal(o.rejected.Load())
	}
	o.limiter = rate.NewLimiter(10, 20)
	for range cap(o.active) {
		o.active <- struct{}{}
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/status", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
	for range cap(o.active) {
		<-o.active
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "durationMicros") {
		t.Fatal(w.Body.String())
	}
}

func TestCoalescedReadSurvivesCancelledWaiter(t *testing.T) {
	c := newReadCache()
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	load := func(ctx context.Context) cachedRead {
		calls.Add(1)
		close(started)
		select {
		case <-release:
		case <-ctx.Done():
		}
		return cachedRead{body: []byte("original retrieval"), code: 200}
	}
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan bool)
	go func() { _, _, ok := c.get(ctx, context.Background(), "testnet:market", time.Minute, load); first <- ok }()
	<-started
	cancel()
	if <-first {
		t.Fatal("cancelled waiter succeeded")
	}
	second := make(chan cachedRead)
	go func() {
		v, _, _ := c.get(context.Background(), context.Background(), "testnet:market", time.Minute, load)
		second <- v
	}()
	close(release)
	if v := <-second; string(v.body) != "original retrieval" {
		t.Fatal(v)
	}
	v, label, ok := c.get(context.Background(), context.Background(), "testnet:market", time.Minute, load)
	if !ok || label != "hit" || calls.Load() != 1 || string(v.body) != "original retrieval" {
		t.Fatal(label, calls.Load())
	}
}

func TestCacheBoundsNetworkIsolationAndErrorRecovery(t *testing.T) {
	c := newReadCache()
	var calls int
	load := func(context.Context) cachedRead { calls++; return cachedRead{body: make([]byte, 1<<20), code: 200} }
	for n := range 80 {
		key := string(rune(n)) + ":mainnet"
		if _, _, ok := c.get(context.Background(), context.Background(), key, time.Minute, load); !ok {
			t.Fatal(n)
		}
	}
	c.mu.Lock()
	if len(c.entries) > 64 || c.bytes > 8<<20 {
		t.Fatal(len(c.entries), c.bytes)
	}
	c.mu.Unlock()
	_, _, _ = c.get(context.Background(), context.Background(), "testnet:key", time.Minute, load)
	_, label, _ := c.get(context.Background(), context.Background(), "mainnet:key", time.Minute, load)
	if label == "hit" {
		t.Fatal("network mixed")
	}
	errLoad := func(context.Context) cachedRead { return cachedRead{body: []byte("error"), code: 502} }
	c.get(context.Background(), context.Background(), "error", time.Minute, errLoad)
	_, label, _ = c.get(context.Background(), context.Background(), "error", time.Minute, load)
	if label != "miss" {
		t.Fatal("error cached")
	}
	c.mu.Lock()
	entry := c.entries["error"]
	entry.expires = time.Now().Add(-time.Second)
	c.entries["error"] = entry
	c.mu.Unlock()
	_, label, _ = c.get(context.Background(), context.Background(), "error", time.Minute, load)
	if label != "miss" {
		t.Fatal("expired reused")
	}
}

func TestReadWorkerBoundAndShutdown(t *testing.T) {
	c := newReadCache()
	root, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{}, 8)
	done := make(chan struct{}, 8)
	load := func(ctx context.Context) cachedRead {
		started <- struct{}{}
		<-ctx.Done()
		return cachedRead{code: 502}
	}
	for n := range 8 {
		go func() { c.get(context.Background(), root, string(rune(n)), time.Minute, load); done <- struct{}{} }()
	}
	for range 8 {
		<-started
	}
	if _, _, ok := c.get(context.Background(), root, "ninth", time.Minute, load); ok {
		t.Fatal("unbounded worker")
	}
	cancel()
	for range 8 {
		<-done
	}
	if len(c.entries) != 0 {
		t.Fatal("shutdown result cached")
	}
}

func TestCapabilitiesAndIngressFailClosed(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected upstream capability request") }))
	defer up.Close()
	client, err := hip4.NewClient(hip4.Config{Network: hip4.Testnet, BaseURL: up.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()
	o := newOperations(slog.New(slog.NewJSONHandler(io.Discard, nil)))
	h := o.handler(context.Background(), api{clients: map[hip4.Network]*hip4.Client{hip4.Testnet: client}, fixture: true})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/capabilities?network=testnet", nil))
	var v struct {
		Network string
		Mode    string
		Data    struct {
			Execution  string
			Operations []struct {
				Operation string
				Enabled   bool
				Provider  *string
			}
		}
		Provenance struct{ Kind string }
	}
	if json.Unmarshal(w.Body.Bytes(), &v) != nil || w.Code != 200 || v.Network != "testnet" || v.Mode != "fixture" || v.Data.Execution != "disabled" || len(v.Data.Operations) != 19 || v.Provenance.Kind != "application_policy" {
		t.Fatal(w.Body.String())
	}
	for _, op := range v.Data.Operations {
		if (op.Operation == "orderSubmission" || op.Operation == "orderCancellation" || op.Operation == "orderStatus") && op.Enabled {
			t.Fatal(op)
		}
	}
	for _, path := range []string{"/api/capabilities?network=other", "/api/capabilities?network=testnet&network=mainnet", "/api/capabilities?network=%zz", "/api/capabilities?secret=ignored"} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 400 {
			t.Fatal(path, w.Code)
		}
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/orders", strings.NewReader("secret")))
	if w.Code != 405 {
		t.Fatal(w.Code)
	}
	o.ready.Store(false)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
}

func TestResponseCacheKeepsProvenanceAndBypassesAccounts(t *testing.T) {
	var calls atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte(`{"coin":"#10","time":18446744073709551615,"levels":[[],[]]}`))
	}))
	defer up.Close()
	client, err := hip4.NewClient(hip4.Config{Network: hip4.Testnet, BaseURL: up.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()
	o := newOperations(slog.New(slog.NewJSONHandler(io.Discard, nil)))
	h := o.handler(context.Background(), api{clients: map[hip4.Network]*hip4.Client{hip4.Testnet: client}})
	var bodies []string
	var ids []string
	for range 2 {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/markets/1/book/0?network=testnet", nil))
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		bodies = append(bodies, w.Body.String())
		ids = append(ids, w.Header().Get("X-Request-ID"))
	}
	if calls.Load() != 1 || bodies[0] != bodies[1] || ids[0] == ids[1] || !strings.Contains(bodies[0], `"sourceTimestamp":"18446744073709551615"`) {
		t.Fatal(calls.Load(), bodies)
	}
	if cacheTTL("/api/balances/0x1111111111111111111111111111111111111111") != 0 {
		t.Fatal("account cache enabled")
	}
}
