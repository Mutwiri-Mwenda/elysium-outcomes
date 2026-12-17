package hip4

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func newTestConcurrencyLimiter(
	t *testing.T,
	limit int,
) *concurrencyLimiter {
	t.Helper()

	limiter, err := newConcurrencyLimiter(limit)

	if err != nil {
		t.Fatal(err)
	}

	return limiter
}

func TestConcurrencyLimiterConfiguration(t *testing.T) {
	tests := []struct {
		name  string
		limit int
		valid bool
	}{
		{"negative", -1, false},
		{"zero", 0, false},
		{"minimum", 1, true},
		{"default", 20, true},
		{"maximum", MaxAllowedConcurrentAttempts, true},
		{"above maximum", MaxAllowedConcurrentAttempts + 1, false},
		{"integer maximum", math.MaxInt, false},
		{"integer minimum", math.MinInt, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limiter, err := newConcurrencyLimiter(
				tt.limit,
			)

			if !tt.valid {
				if !errors.Is(
					err,
					ErrInvalidConcurrencyLimit,
				) {
					t.Fatalf("unexpected error: %v", err)
				}

				if limiter != nil {
					t.Fatal("invalid limiter created")
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if limiter.Capacity() != tt.limit {
				t.Fatal("incorrect capacity")
			}

			if limiter.InFlight() != 0 {
				t.Fatal("new limiter contains active permits")
			}
		})
	}
}

func TestConcurrencyLimiterImmediateAdmission(t *testing.T) {
	limiter := newTestConcurrencyLimiter(t, 2)

	first, ok, err := limiter.TryAcquire()

	if err != nil || !ok || first == nil {
		t.Fatalf("first acquisition failed: %v", err)
	}
	defer first()

	second, ok, err := limiter.TryAcquire()

	if err != nil || !ok || second == nil {
		t.Fatalf("second acquisition failed: %v", err)
	}
	defer second()

	if limiter.InFlight() != 2 {
		t.Fatal("incorrect active permit count")
	}

	third, ok, err := limiter.TryAcquire()

	if err != nil || ok || third != nil {
		t.Fatal("limiter admitted beyond capacity")
	}
}

func TestConcurrencyLimiterReleaseRestoresCapacity(
	t *testing.T,
) {
	limiter := newTestConcurrencyLimiter(t, 1)

	release, err := limiter.Acquire(
		context.Background(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if limiter.InFlight() != 1 {
		t.Fatal("permit was not acquired")
	}

	release()

	if limiter.InFlight() != 0 {
		t.Fatal("permit was not released")
	}

	next, ok, err := limiter.TryAcquire()

	if err != nil || !ok {
		t.Fatal("released capacity was not restored")
	}

	next()
}

func TestConcurrencyLimiterIdempotentRelease(t *testing.T) {
	limiter := newTestConcurrencyLimiter(t, 2)

	first, err := limiter.Acquire(
		context.Background(),
	)
	if err != nil {
		t.Fatal(err)
	}

	second, err := limiter.Acquire(
		context.Background(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer second()

	for range 100 {
		first()
	}

	if limiter.InFlight() != 1 {
		t.Fatal("duplicate release affected another permit")
	}

	second()

	if limiter.InFlight() != 0 {
		t.Fatal("permit leak")
	}
}

func TestConcurrencyLimiterConcurrentRelease(t *testing.T) {
	limiter := newTestConcurrencyLimiter(t, 2)

	first, err := limiter.Acquire(
		context.Background(),
	)
	if err != nil {
		t.Fatal(err)
	}

	second, err := limiter.Acquire(
		context.Background(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer second()

	const workers = 100

	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			first()
		}()
	}

	wg.Wait()

	if limiter.InFlight() != 1 {
		t.Fatal("concurrent release corrupted permit accounting")
	}

	second()

	if limiter.InFlight() != 0 {
		t.Fatal("permit leak")
	}
}

func TestConcurrencyLimiterNilContext(t *testing.T) {
	limiter := newTestConcurrencyLimiter(t, 1)

	var nilContext context.Context
	release, err := limiter.Acquire(nilContext)

	if err == nil || release != nil {
		t.Fatal("nil context accepted")
	}

	if limiter.InFlight() != 0 {
		t.Fatal("invalid acquisition consumed capacity")
	}
}

func TestConcurrencyLimiterUninitialized(t *testing.T) {
	var nilLimiter *concurrencyLimiter
	var zeroLimiter concurrencyLimiter

	for _, limiter := range []*concurrencyLimiter{
		nilLimiter,
		&zeroLimiter,
	} {
		if limiter.Capacity() != 0 {
			t.Fatal("unexpected capacity")
		}

		if limiter.InFlight() != 0 {
			t.Fatal("unexpected active permits")
		}

		release, ok, err := limiter.TryAcquire()

		if release != nil || ok ||
			!errors.Is(err, ErrAdmissionUnavailable) {
			t.Fatal("uninitialized limiter admitted request")
		}

		release, err = limiter.Acquire(
			context.Background(),
		)

		if release != nil ||
			!errors.Is(err, ErrAdmissionUnavailable) {
			t.Fatal("uninitialized limiter admitted request")
		}
	}
}

func TestConcurrencyLimiterAlreadyCancelled(t *testing.T) {
	limiter := newTestConcurrencyLimiter(t, 1)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	release, err := limiter.Acquire(ctx)

	if release != nil ||
		!errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if limiter.InFlight() != 0 {
		t.Fatal("cancelled acquisition leaked capacity")
	}
}

func TestConcurrencyLimiterExpiredDeadline(t *testing.T) {
	limiter := newTestConcurrencyLimiter(t, 1)

	ctx, cancel := context.WithDeadline(
		context.Background(),
		time.Now().Add(-time.Second),
	)
	defer cancel()

	release, err := limiter.Acquire(ctx)

	if release != nil ||
		!errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	if limiter.InFlight() != 0 {
		t.Fatal("expired acquisition leaked capacity")
	}
}

func TestConcurrencyLimiterBlockingAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limiter := newTestConcurrencyLimiter(t, 1)

		first, err := limiter.Acquire(
			context.Background(),
		)
		if err != nil {
			t.Fatal(err)
		}
		defer first()

		type result struct {
			release func()
			err     error
		}

		results := make(chan result, 1)

		go func() {
			release, err := limiter.Acquire(
				context.Background(),
			)

			results <- result{
				release: release,
				err:     err,
			}
		}()

		synctest.Wait()

		select {
		case <-results:
			t.Fatal("request admitted while capacity exhausted")
		default:
		}

		first()

		got := <-results

		if got.err != nil || got.release == nil {
			t.Fatalf("waiting acquisition failed: %v", got.err)
		}

		if limiter.InFlight() != 1 {
			t.Fatal("incorrect active permit count")
		}

		got.release()

		if limiter.InFlight() != 0 {
			t.Fatal("permit leak")
		}
	})
}

func TestConcurrencyLimiterCancellationWhileWaiting(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		limiter := newTestConcurrencyLimiter(t, 1)

		first, err := limiter.Acquire(
			context.Background(),
		)
		if err != nil {
			t.Fatal(err)
		}
		defer first()

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		results := make(chan error, 1)

		go func() {
			release, err := limiter.Acquire(ctx)

			if release != nil {
				release()
				t.Error("cancelled waiter acquired permit")
			}

			results <- err
		}()

		synctest.Wait()

		cancel()

		if err := <-results; !errors.Is(
			err,
			context.Canceled,
		) {
			t.Fatalf("unexpected error: %v", err)
		}

		if limiter.InFlight() != 1 {
			t.Fatal("cancellation affected active permit")
		}

		first()

		if limiter.InFlight() != 0 {
			t.Fatal("cancelled waiter leaked capacity")
		}
	})
}

func TestConcurrencyLimiterDeadlineWhileWaiting(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		limiter := newTestConcurrencyLimiter(t, 1)

		first, err := limiter.Acquire(
			context.Background(),
		)
		if err != nil {
			t.Fatal(err)
		}
		defer first()

		ctx, cancel := context.WithTimeout(
			context.Background(),
			250*time.Millisecond,
		)
		defer cancel()

		start := time.Now()

		release, err := limiter.Acquire(ctx)

		if release != nil ||
			!errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected error: %v", err)
		}

		if elapsed := time.Since(start); elapsed !=
			250*time.Millisecond {
			t.Fatalf("unexpected wait: %s", elapsed)
		}

		if limiter.InFlight() != 1 {
			t.Fatal("deadline affected active permit")
		}

		first()

		if limiter.InFlight() != 0 {
			t.Fatal("deadline leaked capacity")
		}
	})
}
