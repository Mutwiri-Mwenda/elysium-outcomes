package hip4

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestConcurrencyLimiterConcurrentImmediateAdmission(
	t *testing.T,
) {
	const capacity = 20
	const workers = 100

	limiter := newTestConcurrencyLimiter(
		t,
		capacity,
	)

	var admitted atomic.Int64
	var rejected atomic.Int64

	start := make(chan struct{})
	releases := make(chan func(), workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			release, ok, err := limiter.TryAcquire()

			if err != nil {
				t.Error(err)
				return
			}

			if !ok {
				rejected.Add(1)
				return
			}

			admitted.Add(1)

			releases <- release
		}()
	}

	close(start)

	wg.Wait()
	close(releases)

	if got := admitted.Load(); got != capacity {
		t.Fatalf(
			"admitted=%d want=%d",
			got,
			capacity,
		)
	}

	if got := rejected.Load(); got != workers-capacity {
		t.Fatalf(
			"rejected=%d want=%d",
			got,
			workers-capacity,
		)
	}

	if limiter.InFlight() != capacity {
		t.Fatal("incorrect occupied capacity")
	}

	for release := range releases {
		release()
	}

	if limiter.InFlight() != 0 {
		t.Fatal("permit leak")
	}
}

func TestConcurrencyLimiterConcurrentCapacityInvariant(
	t *testing.T,
) {
	synctest.Run(func() {
		const capacity = 20
		const workers = 100
		const iterations = 10

		limiter := newTestConcurrencyLimiter(
			t,
			capacity,
		)

		var active atomic.Int64
		var peak atomic.Int64
		var completed atomic.Int64

		start := make(chan struct{})

		var wg sync.WaitGroup

		for i := 0; i < workers; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				<-start

				for j := 0; j < iterations; j++ {
					release, err := limiter.Acquire(
						context.Background(),
					)

					if err != nil {
						t.Error(err)
						return
					}

					current := active.Add(1)

					if current > capacity {
						t.Errorf(
							"active=%d exceeds capacity=%d",
							current,
							capacity,
						)
					}

					for {
						previous := peak.Load()

						if current <= previous {
							break
						}

						if peak.CompareAndSwap(
							previous,
							current,
						) {
							break
						}
					}

					// Simulate active upstream work.
					time.Sleep(time.Millisecond)

					active.Add(-1)

					release()

					completed.Add(1)
				}
			}()
		}

		close(start)

		wg.Wait()

		if got := completed.Load(); got !=
			workers*iterations {
			t.Fatalf("completed=%d", got)
		}

		if got := peak.Load(); got != capacity {
			t.Fatalf(
				"peak=%d want=%d",
				got,
				capacity,
			)
		}

		if active.Load() != 0 {
			t.Fatal("active work leaked")
		}

		if limiter.InFlight() != 0 {
			t.Fatal("concurrency permits leaked")
		}

		t.Logf(
			"completed=%d peak=%d capacity=%d",
			completed.Load(),
			peak.Load(),
			capacity,
		)
	})
}

func TestConcurrencyLimiterConcurrentCancellation(
	t *testing.T,
) {
	synctest.Run(func() {
		const workers = 100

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

		var cancelled atomic.Int64

		var wg sync.WaitGroup

		for i := 0; i < workers; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				release, err := limiter.Acquire(ctx)

				if release != nil {
					release()
					t.Error("cancelled waiter acquired permit")
					return
				}

				if !errors.Is(err, context.Canceled) {
					t.Errorf("unexpected error: %v", err)
					return
				}

				cancelled.Add(1)
			}()
		}

		synctest.Wait()

		cancel()

		wg.Wait()

		if cancelled.Load() != workers {
			t.Fatal("not all waiting callers were cancelled")
		}

		if limiter.InFlight() != 1 {
			t.Fatal("cancellation corrupted active capacity")
		}

		first()

		if limiter.InFlight() != 0 {
			t.Fatal("cancelled callers leaked permits")
		}

		release, ok, err := limiter.TryAcquire()

		if err != nil || !ok {
			t.Fatal("limiter failed to recover")
		}

		release()
	})
}

func TestConcurrencyLimiterCancellationReleaseRace(
	t *testing.T,
) {
	const iterations = 100

	for i := 0; i < iterations; i++ {
		limiter := newTestConcurrencyLimiter(t, 1)

		first, err := limiter.Acquire(
			context.Background(),
		)
		if err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(
			context.Background(),
		)

		start := make(chan struct{})

		var wg sync.WaitGroup

		wg.Add(3)

		go func() {
			defer wg.Done()

			<-start

			release, err := limiter.Acquire(ctx)

			if err != nil {
				if !errors.Is(err, context.Canceled) {
					t.Errorf("unexpected error: %v", err)
				}

				if release != nil {
					t.Error("failed acquisition returned permit")
					release()
				}

				return
			}

			if release == nil {
				t.Error("successful acquisition missing permit")
				return
			}

			release()
		}()

		go func() {
			defer wg.Done()

			<-start

			cancel()
		}()

		go func() {
			defer wg.Done()

			<-start

			first()
		}()

		close(start)

		wg.Wait()

		cancel()

		if limiter.InFlight() != 0 {
			t.Fatalf(
				"iteration %d leaked permits",
				i,
			)
		}

		release, ok, err := limiter.TryAcquire()

		if err != nil || !ok {
			t.Fatalf(
				"iteration %d failed to restore capacity",
				i,
			)
		}

		release()
	}
}

func TestConcurrencyLimiterPanicCleanup(t *testing.T) {
	limiter := newTestConcurrencyLimiter(t, 1)

	func() {
		defer func() {
			if recover() == nil {
				t.Error("expected simulated panic")
			}
		}()

		release, err := limiter.Acquire(
			context.Background(),
		)
		if err != nil {
			t.Fatal(err)
		}

		defer release()

		panic("simulated operation failure")
	}()

	if limiter.InFlight() != 0 {
		t.Fatal("panic cleanup leaked permit")
	}

	release, ok, err := limiter.TryAcquire()

	if err != nil || !ok {
		t.Fatal("limiter failed to recover after panic")
	}

	release()
}
