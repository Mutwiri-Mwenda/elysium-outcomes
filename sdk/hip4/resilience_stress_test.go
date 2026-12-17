package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestSDKStressVirtualWeightedAdmission(t *testing.T) {
	for _, workers := range []int{10, 50, 100, 250, 500} {
		t.Run(fmt.Sprint(workers), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				config := DefaultRateLimitConfig()
				config.MaxQueuedAttempts = workers
				config.MaxConcurrentAttempts = 4
				controller := newTestAdmissionController(t, config)
				start := time.Now()
				if err := controller.Observe(duplicateCooldown429(start, "1", "2")); err != nil {
					t.Fatal(err)
				}
				var wg sync.WaitGroup
				var peak atomic.Int64
				events := make(chan invariantAdmissionEvent, workers)
				for id := range workers {
					weight := 2
					if id%5 == 0 {
						weight = 20
					}
					wg.Add(1)
					go func() {
						defer wg.Done()
						release, err := controller.Acquire(context.Background(), weight)
						if err != nil {
							t.Error(err)
							return
						}
						events <- invariantAdmissionEvent{at: time.Since(start), weight: weight}
						inFlight := int64(requireAdmissionSnapshot(t, controller).InFlight)
						for previous := peak.Load(); inFlight > previous; previous = peak.Load() {
							if peak.CompareAndSwap(previous, inFlight) {
								break
							}
						}
						time.Sleep(time.Millisecond)
						release()
					}()
				}
				synctest.Wait()
				if snapshot := requireAdmissionSnapshot(t, controller); snapshot.Queued != workers ||
					snapshot.InFlight != 0 || snapshot.Tokens != float64(config.BurstWeight) {
					t.Fatalf("waiting work occupied admission capacity: %+v", snapshot)
				}
				wg.Wait()
				close(events)
				history := make([]invariantAdmissionEvent, 0, workers)
				total := 0
				for event := range events {
					if event.at < 2*time.Second {
						t.Fatalf("admission before cooldown expiry: %v", event)
					}
					history = append(history, event)
					total += event.weight
				}
				if len(history) != workers || total != workers*2+workers/5*18 || peak.Load() > 4 {
					t.Fatalf("admissions=%d weight=%d peak=%d", len(history), total, peak.Load())
				}
				windows := requireRollingAdmissionEnvelope(t, history, config.BurstWeight, config.RefillRate())
				requireLifecycleClean(t, controller)
				t.Logf("workers=%d charged_weight=%d windows=%d peak_in_flight=%d peak_queue=%d virtual_elapsed=%s",
					workers, total, windows, peak.Load(), workers, time.Since(start))
			})
		})
	}
}

func TestSDKStressOverloadCancellationAndBlocking(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		t.Run(fmt.Sprintf("blocked=%t", blocked), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				config := DefaultRateLimitConfig()
				config.MaxConcurrentAttempts = 1
				config.MaxQueuedAttempts = 16
				controller := newTestAdmissionController(t, config)
				initial := acquireTestAdmission(t, controller, 2)
				defer initial()
				type admission struct {
					id      int
					release func()
					err     error
				}
				results := make(chan admission, config.MaxQueuedAttempts)
				cancels := make([]context.CancelFunc, config.MaxQueuedAttempts)
				for id := range cancels {
					ctx, cancel := context.WithCancel(context.Background())
					cancels[id] = cancel
					defer cancel()
					go func() {
						release, err := controller.Acquire(ctx, 2)
						results <- admission{id, release, err}
					}()
					synctest.Wait()
				}

				const overload = 500
				var wg sync.WaitGroup
				for range overload {
					wg.Add(1)
					go func() {
						defer wg.Done()
						release, err := controller.Acquire(context.Background(), 2)
						if release != nil {
							release()
						}
						if !errors.Is(err, ErrAdmissionQueueFull) {
							t.Errorf("overload error = %v", err)
						}
					}()
				}
				wg.Wait()
				if snapshot := requireAdmissionSnapshot(t, controller); snapshot.Queued != len(cancels) ||
					snapshot.InFlight != 1 || snapshot.Tokens != float64(config.BurstWeight-2) {
					t.Fatalf("overload changed resource accounting: %+v", snapshot)
				}

				if blocked {
					err := controller.Observe(duplicateCooldown429(time.Now(), "1", "9999999999999999999999"))
					if !errors.Is(err, ErrCooldownBlocked) {
						t.Fatal(err)
					}
					for range cancels {
						got := <-results
						if got.release != nil || !errors.Is(got.err, ErrCooldownBlocked) {
							t.Fatalf("blocked waiter result: %+v", got)
						}
					}
					if err := controller.Observe(cooldown429("1")); !errors.Is(err, ErrCooldownBlocked) {
						t.Fatalf("finite feedback reopened admission: %v", err)
					}
					independent := newTestAdmissionController(t, config)
					acquireTestAdmission(t, independent, 2)()
					requireLifecycleClean(t, independent)
					initial()
				} else {
					for id := 1; id < len(cancels); id += 2 {
						cancels[id]()
						got := <-results
						if got.id != id || got.release != nil || !errors.Is(got.err, context.Canceled) {
							t.Fatalf("cancelled waiter result: %+v", got)
						}
					}
					initial()
					for id := 0; id < len(cancels); id += 2 {
						got := <-results
						if got.id != id || got.err != nil || got.release == nil {
							t.Fatalf("FIFO survivor: %+v, want id %d", got, id)
						}
						got.release()
					}
					acquireTestAdmission(t, controller, 2)()
				}
				requireLifecycleClean(t, controller)
				wantTokens := config.BurstWeight - 2
				if !blocked {
					wantTokens -= (len(cancels)/2 + 1) * 2
				}
				if got := requireAdmissionSnapshot(t, controller).Tokens; got != float64(wantTokens) {
					t.Fatalf("unexpected final balance %v, want %d", got, wantTokens)
				}
			})
		})
	}
}

type resilienceHTTPSample struct {
	started, firstHTTP time.Time
	latency            time.Duration
	attempts, weight   int
	fault              int
}

type resilienceHTTPMetrics struct {
	elapsed, recovery, p50, p95, p99, firstP95 time.Duration
	attempts, weight, successes, permanent     int
	connections, peak, observedQueue           int
}

// Mixed localhost workload. A fixed seed permutes a balanced fault schedule.
// Each group of five requests contains one 20-unit read and four 2-unit reads.
func runResilienceHTTPWorkload(t testing.TB, workers int, seed int64, mixed bool) resilienceHTTPMetrics {
	t.Helper()
	config := DefaultRateLimitConfig()
	config.WeightPerMinute = 1
	config.BurstWeight = 1199
	config.MaxConcurrentAttempts = 8
	config.MaxQueuedAttempts = workers
	config.MinSharedCooldown = 5 * time.Millisecond
	config.MaxSharedCooldown = 15 * time.Millisecond
	limiter, err := NewRateLimiter(config)
	if err != nil {
		t.Fatal(err)
	}
	faults := rand.New(rand.NewSource(seed)).Perm(workers)
	samples := make([]resilienceHTTPSample, workers)
	for id := range samples {
		samples[id].weight = 2
		if id%5 == 0 {
			samples[id].weight = 20
		}
		samples[id].fault = 11
		if mixed {
			samples[id].fault = faults[id] % 12
		}
	}

	var mu sync.Mutex
	var connections atomic.Int64
	var peak, observedQueue int
	var firstCongestion time.Time
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID   int    `json:"id"`
			Type string `json:"type"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID < 0 || req.ID >= len(samples) {
			t.Errorf("invalid request id=%d: %v", req.ID, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if spec, err := FixedEndpointWeight(req.Type); err != nil || spec != samples[req.ID].weight {
			t.Errorf("unexpected operation weight: %q => %d, %v", req.Type, spec, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		snapshot, err := limiter.controller.Snapshot()
		if err != nil {
			t.Error(err)
		}
		mu.Lock()
		sample := &samples[req.ID]
		sample.attempts++
		attempt, fault := sample.attempts, sample.fault
		if attempt == 1 {
			sample.firstHTTP = time.Now()
			if fault >= 5 && fault <= 8 && firstCongestion.IsZero() {
				firstCongestion = sample.firstHTTP
			}
		}
		peak = max(peak, snapshot.InFlight)
		observedQueue = max(observedQueue, snapshot.Queued)
		mu.Unlock()

		if attempt == 1 {
			switch fault {
			case 0, 1, 2, 3:
				w.WriteHeader([4]int{500, 502, 503, 504}[fault])
				return
			case 4:
				w.WriteHeader(http.StatusBadRequest)
				return
			case 5, 6, 7, 8:
				switch fault {
				case 6:
					w.Header().Add("Retry-After", "0")
					w.Header().Add("Retry-After", "00")
				case 7:
					w.Header().Add("Retry-After", "0")
					w.Header().Add("Retry-After", "invalid")
				case 8:
					w.Header().Set("Content-Length", "100")
				}
				w.WriteHeader(http.StatusTooManyRequests)
				io.WriteString(w, "congestion")
				return
			}
		}
		io.WriteString(w, `{"value":7}`)
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	server.Start()
	defer server.Close()

	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 2
	policy.InitialBackoff = 2 * time.Millisecond
	policy.MaxBackoff = 250 * time.Millisecond
	policy.JitterFraction = 0
	budget := RetryBudget{OperationTimeout: 4 * time.Second, MinAttemptBudget: 100 * time.Millisecond}
	var clients [2]*Client
	for i := range clients {
		client, err := NewClient(Config{Network: Mainnet, BaseURL: server.URL, RateLimiter: limiter,
			RetryPolicy: &policy, RetryBudget: &budget})
		if err != nil {
			t.Fatal(err)
		}
		clients[i] = client
		defer client.CloseIdleConnections()
	}

	begin := time.Now()
	start := make(chan struct{})
	var wg sync.WaitGroup
	for id := range samples {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			sample := &samples[id]
			operation := OperationL2Book
			if sample.weight == 20 {
				operation = OperationOutcomeMeta
			}
			mu.Lock()
			sample.started = time.Now()
			mu.Unlock()
			result, err := executeReadInfo[admittedTestResponse](context.Background(), clients[id%2], operation,
				map[string]any{"type": operation, "id": id}, false)
			sample.latency = time.Since(sample.started)
			if sample.fault == 4 {
				var status *HTTPError
				if result != nil || !errors.As(err, &status) || status.StatusCode != http.StatusBadRequest {
					t.Errorf("operation %d permanent result=%v error=%v", id, result, err)
				}
			} else if err != nil || result == nil || result.Value != 7 {
				t.Errorf("operation %d result=%v error=%v", id, result, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	mu.Lock()
	metrics := resilienceHTTPMetrics{
		elapsed: time.Since(begin), peak: peak, observedQueue: observedQueue,
	}
	if !firstCongestion.IsZero() {
		metrics.recovery = time.Since(firstCongestion)
	}
	metrics.connections = int(connections.Load())

	latency := make([]time.Duration, 0, workers)
	first := make([]time.Duration, 0, workers)
	for id, sample := range samples {
		want := 1
		if sample.fault < 9 && sample.fault != 4 {
			want = 2
		}
		if sample.attempts != want {
			t.Errorf("operation %d fault=%d HTTP attempts=%d want=%d", id, sample.fault, sample.attempts, want)
		}
		metrics.attempts += sample.attempts
		metrics.weight += sample.attempts * sample.weight
		if sample.fault == 4 {
			metrics.permanent++
		} else {
			metrics.successes++
		}
		latency = append(latency, sample.latency)
		first = append(first, sample.firstHTTP.Sub(sample.started))
	}
	mu.Unlock()
	snapshot, err := limiter.controller.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	const tolerance = 1e-6
	remaining := float64(config.BurstWeight - metrics.weight)
	maxRefill := time.Since(begin).Seconds() * config.RefillRate()
	if snapshot.Queued != 0 || snapshot.InFlight != 0 || snapshot.Tokens < remaining-tolerance ||
		snapshot.Tokens > remaining+maxRefill+tolerance || maxRefill >= 1 ||
		metrics.peak > config.MaxConcurrentAttempts || metrics.observedQueue > config.MaxQueuedAttempts {
		t.Fatalf("HTTP workload accounting: %+v, weight=%d refill bound=%v peak=%d observedQueue=%d",
			snapshot, metrics.weight, maxRefill, metrics.peak, metrics.observedQueue)
	}
	slices.Sort(latency)
	slices.Sort(first)
	percentile := func(values []time.Duration, percent int) time.Duration {
		return values[(len(values)*percent+99)/100-1]
	}
	metrics.p50, metrics.p95, metrics.p99 = percentile(latency, 50), percentile(latency, 95), percentile(latency, 99)
	metrics.firstP95 = percentile(first, 95)
	return metrics
}

func TestSDKStressLocalHTTP(t *testing.T) {
	for _, workload := range []struct {
		workers int
		seed    int64
		mixed   bool
	}{{10, 14911, false}, {50, 629580, true}, {100, 629581, true}} {
		t.Run(fmt.Sprintf("workers=%d/seed=%d", workload.workers, workload.seed), func(t *testing.T) {
			got := runResilienceHTTPWorkload(t, workload.workers, workload.seed, workload.mixed)
			t.Logf("operations=%d attempts=%d weight=%d successes=%d permanent=%d connections=%d elapsed=%s first_congestion_to_drain=%s p50=%s p95=%s p99=%s first_HTTP_p95=%s peak=%d observed_queue=%d",
				workload.workers, got.attempts, got.weight, got.successes, got.permanent, got.connections,
				got.elapsed, got.recovery, got.p50, got.p95, got.p99, got.firstP95, got.peak, got.observedQueue)
		})
	}
}

func BenchmarkSDKResilienceHTTP(b *testing.B) {
	const workers = 50
	var total time.Duration
	var attempts, weight int
	for b.Loop() {
		got := runResilienceHTTPWorkload(b, workers, 629580, true)
		total += got.elapsed
		attempts += got.attempts
		weight += got.weight
	}
	b.ReportMetric(float64(b.N*workers)/total.Seconds(), "reads/s")
	b.ReportMetric(float64(attempts)/total.Seconds(), "attempts/s")
	b.ReportMetric(float64(weight)/total.Seconds(), "weight/s")
}
