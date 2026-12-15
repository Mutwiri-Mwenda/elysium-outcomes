package hip4

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

func TestSDKResilienceConcurrentFirstDefaultLimiter(t *testing.T) {
	const child = "HIP4_VERIFY_FIRST_DEFAULT_LIMITER"
	if os.Getenv(child) == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestSDKResilienceConcurrentFirstDefaultLimiter$", "-test.count=1")
		cmd.Env = append(os.Environ(), child+"=1", "GORACE="+os.Getenv("GORACE")+" atexit_sleep_ms=0")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("first initialization subprocess: %v\n%s", err, output)
		}
		return
	}

	if defaultRateLimiter != nil || defaultRateLimiterErr != nil {
		t.Fatal("default limiter was initialized before concurrent construction")
	}
	const workers = 64
	start := make(chan struct{})
	results := make(chan *RateLimiter, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			network := Mainnet
			if i%2 == 1 {
				network = Testnet
			}
			client, err := NewClient(Config{Network: network})
			if err != nil {
				t.Error(err)
				return
			}
			defer client.CloseIdleConnections()
			results <- client.RateLimiter()
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	if len(results) != workers || defaultRateLimiter == nil {
		t.Fatalf("initialized %d clients, want %d", len(results), workers)
	}
	for limiter := range results {
		if limiter != defaultRateLimiter || limiter.Config() != DefaultRateLimitConfig() {
			t.Fatal("default clients disagree on limiter identity or configuration")
		}
	}
}

func TestSDKResilienceSharedReadAccounting(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	started := make(chan struct{})
	finish := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		bodies = append(bodies, string(body))
		attempt := len(bodies)
		mu.Unlock()
		if attempt == 1 {
			close(started)
			<-finish
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, `{"value":7}`)
	}))
	defer server.Close()
	var finishOnce sync.Once
	release := func() { finishOnce.Do(func() { close(finish) }) }
	defer release()

	config := DefaultRateLimitConfig()
	config.WeightPerMinute = 1
	config.MaxConcurrentAttempts = 1
	first := newAdmittedTestClient(t, server, config, 2)
	second, err := NewClient(Config{Network: Testnet, BaseURL: server.URL, RateLimiter: first.RateLimiter()})
	if err != nil {
		t.Fatal(err)
	}
	defer second.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	controller := first.RateLimiter().controller
	payload := &countingRequestMarshaler{}
	result := make(chan error, 1)
	begin := time.Now()
	go func() {
		value, err := executeReadInfo[admittedTestResponse](ctx, first, OperationL2Book, payload, false)
		if err == nil && (value == nil || value.Value != 7) {
			err = errors.New("incorrect retry response")
		}
		result <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("first attempt did not reach HTTP")
	}
	first.CloseIdleConnections()
	snapshot := requireAdmissionSnapshot(t, controller)
	if snapshot.InFlight != 1 {
		t.Fatalf("active permit lost during idle cleanup: %+v", snapshot)
	}
	release()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("retry did not finish")
	}
	heavy := map[string]string{"type": OperationOutcomeMeta}
	for _, invalid := range []struct {
		operation string
		payload   map[string]string
		cause     error
	}{
		{OperationL2Book, heavy, ErrOperationMismatch},
		{"unknown", map[string]string{"type": "unknown"}, ErrUnknownEndpointWeight},
		{OperationRecentTrades, map[string]string{"type": OperationRecentTrades}, ErrDynamicEndpointWeight},
	} {
		if _, err := executeReadInfo[admittedTestResponse](ctx, second, invalid.operation, invalid.payload, false); !errors.Is(err, invalid.cause) {
			t.Fatalf("%s validation returned %v, want %v", invalid.operation, err, invalid.cause)
		}
	}
	value, err := executeReadInfo[admittedTestResponse](ctx, second, OperationOutcomeMeta, heavy, false)
	if err != nil || value == nil || value.Value != 7 {
		t.Fatalf("second client read: value=%v error=%v", value, err)
	}
	snapshot = requireAdmissionSnapshot(t, controller)
	// Full initial burst minus two light attempts and one heavy attempt.
	const expectedWeight = 2 + 2 + 20
	remaining := float64(config.BurstWeight - expectedWeight)
	maxRefill := time.Since(begin).Seconds() * config.RefillRate()
	if snapshot.Tokens < remaining-1e-9 || snapshot.Tokens > remaining+maxRefill+1e-9 || maxRefill >= 1 {
		t.Fatalf("incorrect shared debit: tokens=%v want %v + [0,%v]", snapshot.Tokens, remaining, maxRefill)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 3 || bodies[0] != bodies[1] ||
		bodies[2] != `{"type":"outcomeMeta"}` || payload.calls.Load() != 1 {
		t.Fatalf("unexpected request history: bodies=%q serializations=%d", bodies, payload.calls.Load())
	}
	requireAdmittedClientClean(t, first)
}
