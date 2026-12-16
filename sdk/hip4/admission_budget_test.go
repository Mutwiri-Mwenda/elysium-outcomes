package hip4

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestAdmissionRetryReserveRefillAndCooldown(t *testing.T) {
	const readyAfter = 1250 * time.Millisecond
	for _, tt := range []struct {
		name   string
		cutoff time.Duration
		want   error
	}{
		{"exact reserve with overlapping refill and cooldown", readyAfter, nil},
		{"one nanosecond short", readyAfter - time.Nanosecond, ErrRetryBudgetExhausted},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				controller := newTestAdmissionController(t, DefaultRateLimitConfig())
				release := acquireTestAdmission(t, controller, 40)
				release()
				if err := controller.Observe(cooldown429("1")); err != nil {
					t.Fatal(err)
				}
				start := time.Now()
				cutoff := start.Add(tt.cutoff)
				ctx, cancel := context.WithDeadlineCause(context.Background(), cutoff.Add(time.Nanosecond), ErrRetryBudgetExhausted)
				defer cancel()
				permit, err := controller.acquire(ctx, 20, cutoff)
				if !errors.Is(err, tt.want) {
					t.Fatalf("admission error = %v, want %v", err, tt.want)
				}
				if tt.want == nil {
					if permit == nil || time.Since(start) != readyAfter {
						t.Fatalf("exact-boundary admission elapsed %s", time.Since(start))
					}
					permit()
				} else if permit != nil || time.Since(start) != 0 {
					t.Fatal("impossible admission waited or acquired a permit")
				}
				if got := requireAdmissionSnapshot(t, controller); got.Tokens != 0 {
					t.Fatalf("unexpected token balance: %v", got.Tokens)
				}
				requireLifecycleClean(t, controller)
			})
		})
	}
}

func TestAdmissionRetryReserveUnknownPermitWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()
		config.MaxConcurrentAttempts = 1
		controller := newTestAdmissionController(t, config)
		release := acquireTestAdmission(t, controller, 2)
		start := time.Now()
		cutoff := start.Add(time.Second)
		predCtx, stopPred := context.WithCancel(context.Background())
		defer stopPred()

		type admission struct {
			release func()
			err     error
		}
		predecessor := make(chan admission, 1)
		go func() {
			permit, err := controller.Acquire(predCtx, 2)
			predecessor <- admission{permit, err}
		}()
		synctest.Wait()
		ctx, cancel := context.WithDeadlineCause(context.Background(), cutoff.Add(time.Nanosecond), ErrRetryBudgetExhausted)
		defer cancel()
		successor := make(chan admission, 1)
		go func() {
			permit, err := controller.acquire(ctx, 2, cutoff)
			successor <- admission{permit, err}
		}()
		synctest.Wait()
		if snapshot := requireAdmissionSnapshot(t, controller); snapshot.Queued != 2 || snapshot.InFlight != 1 {
			t.Fatalf("queued callers did not wait for the held permit: %+v", snapshot)
		}
		stopPred()
		if got := <-predecessor; got.release != nil || !errors.Is(got.err, context.Canceled) {
			t.Fatalf("cancelled predecessor: %+v", got)
		}
		time.Sleep(time.Second)
		release()
		got := <-successor
		if got.err != nil || got.release == nil || !time.Now().Equal(cutoff) {
			t.Fatalf("successor missed cutoff after queue promotion: %+v at %v", got, time.Now())
		}
		got.release()
		requireLifecycleClean(t, controller)
	})
}

func TestAdmittedRetryReserveStopsBeforeHTTP(t *testing.T) {
	for _, tt := range []struct {
		name string
		hint string
		want error
	}{
		{"cooldown cannot fit", "5", ErrRetryBudgetExhausted},
		{"blocked controller", "999999999999999999", ErrCooldownBlocked},
	} {
		t.Run(tt.name, func(t *testing.T) {
			limiter, err := NewRateLimiter(DefaultRateLimitConfig())
			if err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) != 1 {
					t.Error("retry dispatched after admission became infeasible")
				}
				observation := limiter.controller.Observe(cooldown429(tt.hint))
				if observation != nil && !errors.Is(observation, ErrCooldownBlocked) {
					t.Error(observation)
				}
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			defer server.Close()
			policy := DefaultRetryPolicy()
			policy.MaxAttempts = 3
			policy.InitialBackoff = time.Millisecond
			policy.JitterFraction = 0
			budget := RetryBudget{OperationTimeout: time.Second, MinAttemptBudget: 250 * time.Millisecond}
			client, err := NewClient(Config{Network: Mainnet, BaseURL: server.URL,
				RetryPolicy: &policy, RetryBudget: &budget, RateLimiter: limiter})
			if err != nil {
				t.Fatal(err)
			}
			defer client.CloseIdleConnections()
			_, err = executeReadInfo[admittedTestResponse](context.Background(), client, OperationL2Book, admittedTestPayload(), false)
			if calls.Load() != 1 || !errors.Is(err, tt.want) {
				t.Fatalf("HTTP calls=%d error=%v, want one call and %v", calls.Load(), err, tt.want)
			}
			if tt.want == ErrRetryBudgetExhausted {
				var retryErr *RetryError
				var status *HTTPError
				if !errors.As(err, &retryErr) || retryErr.Attempts != 1 ||
					!errors.As(err, &status) || status.StatusCode != http.StatusServiceUnavailable {
					t.Fatalf("retry budget error lost the preceding HTTP failure: %v", err)
				}
			}
			requireAdmittedClientClean(t, client)
		})
	}
}

type cancellingReadPayload struct{ cancel context.CancelFunc }

func (p cancellingReadPayload) MarshalJSON() ([]byte, error) {
	p.cancel()
	return []byte(`{"type":"l2Book"}`), nil
}

func TestAdmittedRetryReserveInitialAttemptAndPreparation(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		io.WriteString(w, `{"value":7}`)
	}))
	defer server.Close()
	budget := RetryBudget{OperationTimeout: 5 * time.Second, MinAttemptBudget: 4 * time.Second}
	client, err := newIsolatedFixtureClient(t, Config{Network: Mainnet, BaseURL: server.URL, RetryBudget: &budget})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err = executeReadInfo[admittedTestResponse](ctx, client, OperationL2Book, cancellingReadPayload{cancel}, false)
	if !errors.Is(err, context.Canceled) || calls.Load() != 0 {
		t.Fatalf("preparation cancellation: error=%v calls=%d", err, calls.Load())
	}
	snapshot := requireAdmissionSnapshot(t, client.rateLimiter.controller)
	if snapshot.Tokens != float64(client.rateLimiter.Config().BurstWeight) {
		t.Fatalf("cancelled preparation consumed tokens: %+v", snapshot)
	}

	parent, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	result, err := executeReadInfo[admittedTestResponse](parent, client, OperationL2Book, admittedTestPayload(), false)
	if err != nil || result == nil || result.Value != 7 || calls.Load() != 1 {
		t.Fatalf("initial attempt incorrectly required a retry reserve: result=%v error=%v calls=%d", result, err, calls.Load())
	}
	requireAdmittedClientClean(t, client)
}

type cancelAfterDebitContext struct {
	context.Context
	controller *admissionController
	cancel     context.CancelFunc
}

func (c cancelAfterDebitContext) Err() error {
	now := time.Now()
	if c.controller.bucket.limiter.TokensAt(now) < float64(c.controller.config.BurstWeight) {
		c.cancel()
	}
	return c.Context.Err()
}

func TestAdmittedRetryReserveCancellationAfterDebit(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
	}))
	defer server.Close()
	synctest.Test(t, func(t *testing.T) {
		client, err := newIsolatedFixtureClient(t, Config{Network: Mainnet, BaseURL: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		request, err := prepareWeightedReadRequest(OperationL2Book, admittedTestPayload(), client.rateLimiter.Config())
		if err != nil {
			t.Fatal(err)
		}
		parent, cancel := context.WithCancel(context.Background())
		defer cancel()
		controller := client.rateLimiter.controller
		ctx := cancelAfterDebitContext{parent, controller, cancel}

		_, err = executeAdmittedAttempt[admittedTestResponse](ctx, client, request, false, 0)
		if !errors.Is(err, context.Canceled) || calls.Load() != 0 {
			t.Fatalf("post-debit cancellation: calls=%d error=%v", calls.Load(), err)
		}
		if got := requireAdmissionSnapshot(t, controller).Tokens; got != float64(controller.config.BurstWeight-request.weight) {
			t.Fatalf("post-debit cancellation refunded tokens: %v", got)
		}
		requireLifecycleClean(t, controller)
	})
}

func TestAdmittedRetryReserveExpiresWhilePermitHeld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()
		config.MaxConcurrentAttempts = 1
		limiter, err := NewRateLimiter(config)
		if err != nil {
			t.Fatal(err)
		}
		// An invalid local address makes accidental dispatch observable as
		// a transport error instead of the expected budget error.
		client, err := NewClient(Config{Network: Mainnet, BaseURL: "http://127.0.0.1:0", RateLimiter: limiter})
		if err != nil {
			t.Fatal(err)
		}
		defer client.CloseIdleConnections()
		request, err := prepareWeightedReadRequest(OperationL2Book, admittedTestPayload(), limiter.Config())
		if err != nil {
			t.Fatal(err)
		}
		release := acquireTestAdmission(t, limiter.controller, 2)
		defer release()
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, err = executeAdmittedAttempt[admittedTestResponse](ctx, client, request, false, time.Second)
		if !errors.Is(err, ErrRetryBudgetExhausted) || ctx.Err() != nil || time.Since(start) != time.Second+time.Nanosecond {
			t.Fatalf("permit wait did not stop at admission cutoff: elapsed=%s error=%v context=%v", time.Since(start), err, ctx.Err())
		}
		if got := requireAdmissionSnapshot(t, limiter.controller); got.InFlight != 1 || got.Queued != 0 ||
			got.Tokens != float64(config.BurstWeight) {
			t.Fatalf("expired admission changed controller resources: %+v", got)
		}
	})
}
