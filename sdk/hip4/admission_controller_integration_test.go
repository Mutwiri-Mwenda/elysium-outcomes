package hip4

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestAdmissionControllerFIFO(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		config.MaxConcurrentAttempts = 1

		controller := newTestAdmissionController(
			t,
			config,
		)

		first := acquireTestAdmission(
			t,
			controller,
			2,
		)

		const workers = 10

		order := make(chan int, workers)

		var wg sync.WaitGroup

		for i := range workers {
			wg.Add(1)

			go func(index int) {
				defer wg.Done()

				release, err := controller.Acquire(
					context.Background(),
					2,
				)

				if err != nil {
					t.Error(err)
					return
				}

				defer release()

				order <- index
			}(i)

			// Establish insertion order before
			// starting the next caller.
			synctest.Wait()

			snapshot := requireAdmissionSnapshot(
				t,
				controller,
			)

			if snapshot.Queued != i+1 {
				t.Fatal("unexpected queue length")
			}
		}

		first()

		wg.Wait()
		close(order)

		expected := 0

		for index := range order {
			if index != expected {
				t.Fatalf(
					"FIFO violation: got=%d want=%d",
					index,
					expected,
				)
			}

			expected++
		}

		if expected != workers {
			t.Fatal("missing admissions")
		}

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 0 ||
			snapshot.Queued != 0 {
			t.Fatal("resources leaked")
		}
	})
}

func TestAdmissionControllerHeavyRequestNoBypass(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		initial := acquireTestAdmission(
			t,
			controller,
			40,
		)

		initial()

		start := time.Now()

		type result struct {
			weight  int
			elapsed time.Duration
		}

		results := make(chan result, 2)

		var wg sync.WaitGroup

		acquire := func(weight int) {
			defer wg.Done()

			release, err := controller.Acquire(
				context.Background(),
				weight,
			)

			if err != nil {
				t.Error(err)
				return
			}

			defer release()

			results <- result{
				weight:  weight,
				elapsed: time.Since(start),
			}
		}

		wg.Add(1)
		go acquire(20)

		synctest.Wait()

		time.Sleep(250 * time.Millisecond)

		wg.Add(1)
		go acquire(2)

		synctest.Wait()

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.Queued != 2 ||
			snapshot.InFlight != 0 ||
			snapshot.Tokens != 4 {
			t.Fatalf("unexpected state: %+v", snapshot)
		}

		wg.Wait()
		close(results)

		first := <-results
		second := <-results

		if first.weight != 20 ||
			first.elapsed != 1250*time.Millisecond {
			t.Fatalf("unexpected first admission: %+v", first)
		}

		if second.weight != 2 ||
			second.elapsed != 1375*time.Millisecond {
			t.Fatalf("unexpected second admission: %+v", second)
		}
	})
}

func TestAdmissionControllerQueueOverload(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		config.MaxConcurrentAttempts = 1
		config.MaxQueuedAttempts = 3

		controller := newTestAdmissionController(
			t,
			config,
		)

		active := acquireTestAdmission(
			t,
			controller,
			2,
		)

		defer active()

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		results := make(chan error, 3)

		for range 3 {
			go func() {
				release, err := controller.Acquire(ctx, 2)

				if release != nil {
					release()
				}

				results <- err
			}()
		}

		synctest.Wait()

		start := time.Now()

		release, err := controller.Acquire(
			context.Background(),
			2,
		)

		if release != nil ||
			!errors.Is(err, ErrAdmissionQueueFull) {
			t.Fatalf("unexpected result: %v", err)
		}

		if time.Since(start) != 0 {
			t.Fatal("overload rejection waited")
		}

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 1 ||
			snapshot.Queued != 3 ||
			snapshot.Tokens != 38 {
			t.Fatalf("unexpected state: %+v", snapshot)
		}

		cancel()

		for range 3 {
			if err := <-results; !errors.Is(
				err,
				context.Canceled,
			) {
				t.Fatalf("unexpected error: %v", err)
			}
		}

		snapshot = requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.Queued != 0 ||
			snapshot.InFlight != 1 {
			t.Fatal("queue cancellation leaked resources")
		}
	})
}

func TestAdmissionControllerCancelledHeadPromotesNext(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		initial := acquireTestAdmission(
			t,
			controller,
			40,
		)

		initial()

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		headResult := make(chan error, 1)

		go func() {
			release, err := controller.Acquire(ctx, 40)

			if release != nil {
				release()
			}

			headResult <- err
		}()

		synctest.Wait()

		nextResult := make(chan error, 1)

		go func() {
			release, err := controller.Acquire(
				context.Background(),
				2,
			)

			if release != nil {
				release()
			}

			nextResult <- err
		}()

		synctest.Wait()

		time.Sleep(250 * time.Millisecond)

		cancel()

		if err := <-headResult; !errors.Is(
			err,
			context.Canceled,
		) {
			t.Fatalf("unexpected head error: %v", err)
		}

		start := time.Now()

		if err := <-nextResult; err != nil {
			t.Fatal(err)
		}

		if time.Since(start) != 0 {
			t.Fatal("eligible successor was delayed")
		}

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.Queued != 0 ||
			snapshot.InFlight != 0 ||
			snapshot.Tokens != 2 {
			t.Fatalf("unexpected state: %+v", snapshot)
		}
	})
}

func TestAdmissionControllerCooldownOverridesRelease(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		config.MaxConcurrentAttempts = 1

		controller := newTestAdmissionController(
			t,
			config,
		)

		first := acquireTestAdmission(
			t,
			controller,
			2,
		)

		results := make(chan error, 1)

		start := time.Now()

		go func() {
			release, err := controller.Acquire(
				context.Background(),
				2,
			)

			if release != nil {
				release()
			}

			results <- err
		}()

		synctest.Wait()

		if err := controller.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		first()

		synctest.Wait()

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 0 ||
			snapshot.Queued != 1 {
			t.Fatal("permit release bypassed cooldown")
		}

		if err := <-results; err != nil {
			t.Fatal(err)
		}

		if time.Since(start) != 5*time.Second {
			t.Fatal("cooldown was not respected")
		}
	})
}

func TestAdmissionControllerBlockedWakesAllWaiters(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		if err := controller.Observe(
			cooldown429("60"),
		); err != nil {
			t.Fatal(err)
		}

		const workers = 100

		results := make(chan error, workers)

		for range workers {
			go func() {
				release, err := controller.Acquire(
					context.Background(),
					2,
				)

				if release != nil {
					release()
				}

				results <- err
			}()
		}

		synctest.Wait()

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.Queued != workers {
			t.Fatal("incorrect initial queue length")
		}

		err := controller.Observe(duplicateCooldown429(time.Now(), "1", "999999999999999999999999999"))

		if !errors.Is(err, ErrCooldownBlocked) {
			t.Fatal(err)
		}

		start := time.Now()

		for range workers {
			if err := <-results; !errors.Is(
				err,
				ErrCooldownBlocked,
			) {
				t.Fatalf("unexpected error: %v", err)
			}
		}

		if time.Since(start) != 0 {
			t.Fatal("blocked waiters were not promptly notified")
		}

		if err := controller.Observe(duplicateCooldown429(time.Now(), "1", "2")); !errors.Is(err, ErrCooldownBlocked) {
			t.Fatalf("finite observation reopened admission: %v", err)
		}
		snapshot = requireAdmissionSnapshot(
			t,
			controller,
		)

		if !snapshot.Blocked ||
			snapshot.Queued != 0 ||
			snapshot.InFlight != 0 {
			t.Fatal("blocked transition leaked resources")
		}
	})
}

func TestAdmissionControllerConcurrentCapacity(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		const workers = 100

		var active atomic.Int64
		var peak atomic.Int64
		var completed atomic.Int64

		var wg sync.WaitGroup

		for range workers {
			wg.Add(1)

			go func() {
				defer wg.Done()

				release, err := controller.Acquire(
					context.Background(),
					2,
				)

				if err != nil {
					t.Error(err)
					return
				}

				defer release()

				current := active.Add(1)

				for {
					previous := peak.Load()

					if current <= previous ||
						peak.CompareAndSwap(previous, current) {
						break
					}
				}

				if current > DefaultMaxConcurrentAttempts {
					t.Error("concurrency limit exceeded")
				}

				time.Sleep(100 * time.Millisecond)

				active.Add(-1)
				completed.Add(1)
			}()
		}

		wg.Wait()

		if completed.Load() != workers {
			t.Fatal("not all callers completed")
		}

		if peak.Load() > DefaultMaxConcurrentAttempts {
			t.Fatal("concurrency invariant violated")
		}

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 0 ||
			snapshot.Queued != 0 ||
			active.Load() != 0 {
			t.Fatal("resources leaked")
		}
	})
}

func TestAdmissionControllerWeightedEnvelope(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		start := time.Now()

		const requests = 500

		for i := range requests {
			release := acquireTestAdmission(
				t,
				controller,
				2,
			)

			release()

			elapsed := time.Since(start).Seconds()

			consumed := float64((i + 1) * 2)

			allowed := float64(DefaultBurstWeight) +
				controller.Config().RefillRate()*elapsed

			if consumed > allowed+0.000001 {
				t.Fatalf(
					"weight envelope violated: consumed=%f allowed=%f",
					consumed,
					allowed,
				)
			}
		}

		if elapsed := time.Since(start); elapsed !=
			60*time.Second {
			t.Fatalf("unexpected elapsed time: %s", elapsed)
		}

		ctx, cancel := context.WithTimeout(
			context.Background(),
			time.Millisecond,
		)
		defer cancel()

		release, err := controller.Acquire(ctx, 2)

		if release != nil ||
			!errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected result: %v", err)
		}

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 0 ||
			snapshot.Queued != 0 {
			t.Fatal("deadline leaked resources")
		}
	})
}

func duplicateCooldown429(completed time.Time, first string, rest ...string) error {
	httpErr := &HTTPError{StatusCode: http.StatusTooManyRequests, RetryAfter: first}
	return withRetryAfterMetadata(httpErr, append([]string{first}, rest...), completed)
}

func TestAdmissionControllerNormalizedCooldownDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()
		controller := newTestAdmissionController(t, config)
		completed := time.Now()
		failure := duplicateCooldown429(completed, "1", "8")
		time.Sleep(2 * time.Second)

		start := make(chan struct{})
		var wg sync.WaitGroup
		for _, value := range []string{"2", "4", "6"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if err := controller.Observe(duplicateCooldown429(completed, "1", value)); err != nil {
					t.Error(err)
				}
			}()
		}
		close(start)
		if err := controller.Observe(failure); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		if err := controller.Observe(duplicateCooldown429(completed, "1", "3")); err != nil {
			t.Fatal(err)
		}
		until := requireAdmissionSnapshot(t, controller).CooldownUntil
		if want := completed.Add(8 * time.Second); !until.Equal(want) {
			t.Fatalf("cooldown=%v, want %v", until, want)
		}

		policy := DefaultRetryPolicy()
		policy.MaxBackoff = 10 * time.Second
		delay, err := calculateRetrySchedule(policy, 1, failure, time.Now(), deterministicBackoff)
		if err != nil || !time.Now().Add(delay).Equal(until) {
			t.Fatalf("scheduler delay=%v error=%v, cooldown=%v", delay, err, until)
		}

		type outcome struct {
			at  time.Time
			err error
		}
		result := make(chan outcome, 1)
		go func() {
			release, err := controller.Acquire(context.Background(), 2)
			if release != nil {
				release()
			}
			result <- outcome{time.Now(), err}
		}()
		synctest.Wait()
		if snapshot := requireAdmissionSnapshot(t, controller); snapshot.Queued != 1 || snapshot.InFlight != 0 {
			t.Fatalf("caller was not waiting for cooldown: %+v", snapshot)
		}
		time.Sleep(5 * time.Second)
		select {
		case early := <-result:
			t.Fatalf("caller completed before cooldown expiration: %+v", early)
		default:
		}
		got := <-result
		if got.err != nil || !got.at.Equal(until) {
			t.Fatalf("admission at %v, want %v, error %v", got.at, until, got.err)
		}
		requireLifecycleClean(t, controller)
	})
}
