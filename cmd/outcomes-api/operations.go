package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"golang.org/x/time/rate"
)

type cachedRead struct {
	body    []byte
	header  http.Header
	code    int
	expires time.Time
}
type readFlight struct {
	done   chan struct{}
	result cachedRead
}
type readCache struct {
	mu      sync.Mutex
	entries map[string]cachedRead
	flights map[string]*readFlight
	bytes   int
}

func newReadCache() *readCache {
	return &readCache{entries: map[string]cachedRead{}, flights: map[string]*readFlight{}}
}

// capture bounds serialized application output, including failures.
type capture struct {
	header   http.Header
	body     []byte
	code     int
	overflow bool
}

func (w *capture) Header() http.Header { return w.header }
func (w *capture) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
}
func (w *capture) Write(body []byte) (int, error) {
	if w.code == 0 {
		w.code = 200
	}
	n := len(body)
	if len(w.body)+n > 2<<20 {
		w.overflow = true
	} else if !w.overflow {
		w.body = append(w.body, body...)
	}
	return n, nil
}

// Read workers are bounded independently of waiters. One canceled waiter cannot
// cancel another's observation. Shutdown cancels all outstanding workers.
func (c *readCache) get(ctx context.Context, root context.Context, key string, ttl time.Duration, load func(context.Context) cachedRead) (cachedRead, string, bool) {
	c.mu.Lock()
	if hit, ok := c.entries[key]; ok && time.Now().Before(hit.expires) {
		c.mu.Unlock()
		return hit, "hit", true
	}
	f, exists := c.flights[key]
	label := "coalesced"
	if !exists {
		if len(c.flights) >= 8 {
			c.mu.Unlock()
			return cachedRead{}, "busy", false
		}
		f = &readFlight{done: make(chan struct{})}
		c.flights[key] = f
		label = "miss"
		go func() {
			worker, cancel := context.WithTimeout(root, 12*time.Second)
			defer cancel()
			value := load(worker)
			c.mu.Lock()
			defer c.mu.Unlock()
			if value.code == 200 && len(value.body) <= 2<<20 && worker.Err() == nil {
				// Bounded FIFO-free eviction: discard old entries until within
				// both limits. Eviction affects performance, never provenance.
				if old, ok := c.entries[key]; ok {
					c.bytes -= len(old.body)
					delete(c.entries, key)
				}
				for len(c.entries) >= 64 || c.bytes+len(value.body) > 8<<20 {
					for k, old := range c.entries {
						c.bytes -= len(old.body)
						delete(c.entries, k)
						break
					}
				}
				value.expires = time.Now().Add(ttl)
				c.entries[key] = value
				c.bytes += len(value.body)
			}
			f.result = value
			delete(c.flights, key)
			close(f.done)
		}()
	}
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return cachedRead{}, "cancelled", false
	case <-f.done:
		return f.result, label, true
	}
}

type operations struct {
	cache          *readCache
	limiter        *rate.Limiter
	active         chan struct{}
	requests       atomic.Uint64
	rejected       atomic.Uint64
	errors         atomic.Uint64
	durationMicros atomic.Uint64
	ready          atomic.Bool
	log            *slog.Logger
}

type requestIDKey struct{}

func newOperations(logger *slog.Logger) *operations {
	o := &operations{cache: newReadCache(), limiter: rate.NewLimiter(10, 20), active: make(chan struct{}, 32), log: logger}
	o.ready.Store(true)
	return o
}
func jsonError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}
func cacheTTL(path string) time.Duration {
	p := strings.Split(strings.TrimPrefix(path, "/api/"), "/")
	if len(p) == 1 && p[0] == "markets" {
		return 30 * time.Second
	}
	if len(p) >= 2 && p[0] == "markets" {
		id, e := strconv.ParseUint(p[1], 10, 64)
		if e != nil || strconv.FormatUint(id, 10) != p[1] {
			return 0
		}
		if len(p) == 4 && p[2] == "activity" && (p[3] == "0" || p[3] == "1") {
			return time.Minute
		}
		if len(p) == 4 && p[2] == "book" && (p[3] == "0" || p[3] == "1") {
			return time.Second
		}
		if len(p) == 3 && p[2] == "settlement" {
			return 10 * time.Second
		}
	}
	return 0
}
func (o *operations) handler(root context.Context, a api) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		w.Header().Set("Cache-Control", "no-store")
		o.requests.Add(1)
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			jsonError(w, 503, "Request identity unavailable")
			return
		}
		w.Header().Set("X-Request-ID", hex.EncodeToString(id[:]))
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, hex.EncodeToString(id[:])))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Incoming correlation headers, addresses, URLs and query text are
		// deliberately not logged. Metrics contain no account labels.
		resultCode := 200
		defer func() {
			o.durationMicros.Add(uint64(time.Since(started).Microseconds()))
			o.log.Info("application_request", "request_id", hex.EncodeToString(id[:]), "status", resultCode, "duration_ms", time.Since(started).Milliseconds())
		}()
		if r.Method != "GET" && !(r.URL.Path == "/api/research" && r.Method == "POST") && !(a.testnet != nil && strings.HasPrefix(r.URL.Path, "/api/testnet/") && r.Method == "POST") {
			resultCode = 405
			w.Header().Set("Allow", "GET")
			jsonError(w, 405, "GET required")
			return
		}
		if r.URL.Path == "/healthz" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{\"status\":\"ok\"}\n"))
			return
		}
		if r.URL.Path == "/readyz" {
			if !o.ready.Load() {
				resultCode = 503
				jsonError(w, 503, "Not ready")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{\"status\":\"ready\"}\n"))
			return
		}
		if !o.ready.Load() {
			resultCode = 503
			jsonError(w, 503, "Service draining")
			return
		}
		if !o.limiter.Allow() {
			o.rejected.Add(1)
			resultCode = 429
			w.Header().Set("Retry-After", "1")
			jsonError(w, 429, "Request budget exceeded")
			return
		}
		select {
		case o.active <- struct{}{}:
			defer func() { <-o.active }()
		default:
			o.rejected.Add(1)
			resultCode = 503
			jsonError(w, 503, "Request capacity reached")
			return
		}
		if r.URL.Path == "/metrics" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]uint64{"requests": o.requests.Load(), "rejected": o.rejected.Load(), "errors": o.errors.Load(), "durationMicros": o.durationMicros.Load()})
			return
		}
		if a.testnet != nil && strings.HasPrefix(r.URL.Path, "/api/testnet/") {
			buffer := &capture{header: make(http.Header)}
			a.testnet.serve(buffer, r)
			resultCode = buffer.code
			if resultCode == 0 {
				resultCode = 200
			}
			if resultCode >= 500 {
				o.errors.Add(1)
			}
			for key, values := range buffer.header {
				for _, value := range values {
					w.Header().Add(key, value)
				}
			}
			if buffer.overflow {
				resultCode = 502
				jsonError(w, 502, "Testnet response limit exceeded")
				return
			}
			w.WriteHeader(resultCode)
			w.Write(buffer.body)
			return
		}
		if r.URL.Path == "/api/intelligence" || r.URL.Path == "/api/research" {
			a.serveIntelligence(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/history") {
			a.serveHistory(w, r)
			return
		}
		if len(r.URL.RawQuery) > 64 || len(r.URL.Path) > 256 {
			resultCode = 400
			jsonError(w, 400, "Invalid query or path")
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		for k, v := range query {
			if k != "network" || len(v) != 1 {
				err = context.Canceled
			}
		}
		network := query.Get("network")
		if network == "" {
			network = "mainnet"
		}
		if err != nil || (network != "mainnet" && network != "testnet") {
			resultCode = 400
			jsonError(w, 400, "Invalid query or network")
			return
		}
		if r.URL.Path == "/api/underlyings" || strings.HasPrefix(r.URL.Path, "/api/underlyings/") {
			if parts := strings.Split(r.URL.Path, "/"); len(parts) == 7 && parts[4] == "perp" {
				a.pulse.serve(root, w, r, parts[3], parts[5], parts[6])
			} else {
				a.gecko.serve(root, w, r)
			}
			return
		}
		if strings.HasSuffix(r.URL.Path, "/stream") {
			a.serveMarketStream(w, r, hip4.Network(network))
			return
		}
		load := func(ctx context.Context) cachedRead {
			loadStart := time.Now()
			defer func() {
				o.log.Info("read_load", "network", network, "duration_ms", time.Since(loadStart).Milliseconds())
			}()
			buffer := &capture{header: make(http.Header)}
			a.serve(buffer, r.Clone(context.WithValue(ctx, requestIDKey{}, hex.EncodeToString(id[:]))))
			if buffer.overflow {
				return cachedRead{[]byte("{\"error\":\"Observation size limit exceeded\"}\n"), http.Header{"Content-Type": []string{"application/json"}}, 502, time.Time{}}
			}
			return cachedRead{buffer.body, buffer.header, buffer.code, time.Time{}}
		}
		ttl := cacheTTL(r.URL.Path)
		// A cached preview could outlive its two-second pin freshness budget.
		if network == "testnet" && a.preview != nil && !a.fixture && (strings.Contains(r.URL.Path, "/book/") || strings.HasSuffix(r.URL.Path, "/settlement")) {
			ttl = 0
		}
		var value cachedRead
		label := "bypass"
		if ttl > 0 {
			var ok bool
			value, label, ok = o.cache.get(r.Context(), root, network+":"+r.URL.Path, ttl, load)
			if !ok {
				resultCode = 503
				jsonError(w, 503, "Observation pending or capacity reached")
				return
			}
		} else {
			value = load(r.Context())
		}
		for k, values := range value.header {
			for _, v := range values {
				w.Header().Add(k, v)
			}
		}
		o.log.Info("observation_cache", "result", label)
		w.Header().Set("X-Observation-Cache", label)
		w.Header().Set("Cache-Control", "no-store")
		resultCode = value.code
		if resultCode >= 500 {
			o.errors.Add(1)
		}
		w.WriteHeader(value.code)
		w.Write(value.body)
	})
}

func (o *operations) report(ctx context.Context, a api) {
	start := time.Now()
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			connected := 0
			if a.marketStream.stream != nil {
				for _, network := range []hip4.Network{hip4.Mainnet, hip4.Testnet} {
					status, err := a.marketStream.stream.Status(network)
					if err == nil && status.Connected {
						connected++
					}
				}
			}
			var scan time.Time
			storageAlert := false
			if s := a.intelligence; s != nil {
				s.mu.Lock()
				scan = s.lastScan
				storageAlert = s.lastError != "" || s.historyError != ""
				s.mu.Unlock()
			}
			o.log.Info("service_health", "uptime_seconds", int64(time.Since(start)/time.Second), "requests", o.requests.Load(), "errors", o.errors.Load(), "rejected", o.rejected.Load(), "connected_networks", connected, "sse_clients", len(a.marketStream.slots), "last_scan", scan, "storage_alert", storageAlert)
		}
	}
}
