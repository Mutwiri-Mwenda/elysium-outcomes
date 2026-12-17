package hip4

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type lifecycleAdmissionResult struct {
	release func()
	err     error
}

func requireLifecycleClean(
	t *testing.T,
	controller *admissionController,
) {
	t.Helper()

	snapshot := requireAdmissionSnapshot(
		t,
		controller,
	)

	if snapshot.InFlight != 0 ||
		snapshot.Queued != 0 {
		t.Fatalf(
			"resource leak: inFlight=%d queued=%d",
			snapshot.InFlight,
			snapshot.Queued,
		)
	}
}

func validateLifecycleResult(
	t *testing.T,
	result lifecycleAdmissionResult,
) {
	t.Helper()

	switch {
	case result.err == nil:
		if result.release == nil {
			t.Fatal("successful admission has no permit")
		}

		result.release()
		result.release()

	case errors.Is(result.err, context.Canceled):
		if result.release != nil {
			result.release()
			t.Fatal("cancelled admission returned a permit")
		}

	default:
		if result.release != nil {
			result.release()
		}

		t.Fatalf(
			"unexpected admission error: %v",
			result.err,
		)
	}
}

// FT-001: cancellation races with immediate admission.
func TestAdmissionLifecycleCancellationVsAdmission(
	t *testing.T,
) {
	const iterations = 100

	for range iterations {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		ctx, cancel := context.WithCancel(
			context.Background(),
		)

		start := make(chan struct{})
		results := make(
			chan lifecycleAdmissionResult,
			1,
		)

		var wg sync.WaitGroup

		wg.Add(2)

		go func() {
			defer wg.Done()

			<-start

			release, err := controller.Acquire(
				ctx,
				2,
			)

			results <- lifecycleAdmissionResult{
				release: release,
				err:     err,
			}
		}()

		go func() {
			defer wg.Done()

			<-start

			cancel()
		}()

		close(start)

		wg.Wait()

		validateLifecycleResult(t, <-results)

		requireLifecycleClean(t, controller)

		// Confirm that the controller remains usable.
		release := acquireTestAdmission(
			t,
			controller,
			2,
		)

		release()

		requireLifecycleClean(t, controller)

		cancel()
	}
}

// FT-002: cancellation occurs at the same virtual
// instant that sufficient tokens become available.
func TestAdmissionLifecycleCancellationVsRefill(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		const iterations = 100

		for range iterations {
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

			results := make(
				chan lifecycleAdmissionResult,
				1,
			)

			go func() {
				release, err := controller.Acquire(
					ctx,
					2,
				)

				results <- lifecycleAdmissionResult{
					release: release,
					err:     err,
				}
			}()

			synctest.Wait()

			snapshot := requireAdmissionSnapshot(
				t,
				controller,
			)

			if snapshot.Queued != 1 ||
				snapshot.InFlight != 0 ||
				snapshot.Tokens != 0 {
				t.Fatalf(
					"incorrect waiting state: %+v",
					snapshot,
				)
			}

			// Two tokens become available after
			// 125ms at a refill rate of 16/s.
			time.Sleep(125 * time.Millisecond)

			cancel()

			result := <-results

			validateLifecycleResult(t, result)

			requireLifecycleClean(t, controller)

			snapshot = requireAdmissionSnapshot(
				t,
				controller,
			)

			wantTokens := float64(2)

			if result.err == nil {
				wantTokens = 0
			}

			if snapshot.Tokens != wantTokens {
				t.Fatalf(
					"tokens=%f want=%f",
					snapshot.Tokens,
					wantTokens,
				)
			}
		}
	})
}

// FT-003: cancellation races with release of the
// permit required by the head of the FIFO queue.
func TestAdmissionLifecycleCancellationVsPromotion(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		const iterations = 100

		for range iterations {
			config := DefaultRateLimitConfig()
			config.MaxConcurrentAttempts = 1

			controller := newTestAdmissionController(
				t,
				config,
			)

			initial := acquireTestAdmission(
				t,
				controller,
				2,
			)

			ctx, cancel := context.WithCancel(
				context.Background(),
			)

			headResults := make(
				chan lifecycleAdmissionResult,
				1,
			)

			nextResults := make(
				chan lifecycleAdmissionResult,
				1,
			)

			go func() {
				release, err := controller.Acquire(
					ctx,
					2,
				)

				headResults <- lifecycleAdmissionResult{
					release: release,
					err:     err,
				}
			}()

			synctest.Wait()

			go func() {
				release, err := controller.Acquire(
					context.Background(),
					2,
				)

				nextResults <- lifecycleAdmissionResult{
					release: release,
					err:     err,
				}
			}()

			synctest.Wait()

			snapshot := requireAdmissionSnapshot(
				t,
				controller,
			)

			if snapshot.Queued != 2 ||
				snapshot.InFlight != 1 {
				t.Fatalf(
					"incorrect initial state: %+v",
					snapshot,
				)
			}

			start := make(chan struct{})

			var wg sync.WaitGroup

			wg.Add(2)

			go func() {
				defer wg.Done()

				<-start

				cancel()
			}()

			go func() {
				defer wg.Done()

				<-start

				initial()
			}()

			close(start)

			wg.Wait()

			head := <-headResults

			validateLifecycleResult(t, head)

			next := <-nextResults

			if next.err != nil ||
				next.release == nil {
				t.Fatalf(
					"successor admission failed: %v",
					next.err,
				)
			}

			next.release()

			requireLifecycleClean(t, controller)

			snapshot = requireAdmissionSnapshot(
				t,
				controller,
			)

			wantTokens := float64(36)

			if head.err == nil {
				wantTokens = 34
			}

			if snapshot.Tokens != wantTokens {
				t.Fatalf(
					"tokens=%f want=%f",
					snapshot.Tokens,
					wantTokens,
				)
			}

			cancel()
		}
	})
}

// FT-004: cooldown activation races with release
// of the concurrency permit.
//
// Either admission before cooldown observation or
// admission after expiration is valid.
func TestAdmissionLifecycleCooldownVsRelease(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		const iterations = 100

		for range iterations {
			config := DefaultRateLimitConfig()
			config.MaxConcurrentAttempts = 1

			controller := newTestAdmissionController(
				t,
				config,
			)

			initial := acquireTestAdmission(
				t,
				controller,
				2,
			)

			type timedResult struct {
				release func()
				err     error
				elapsed time.Duration
			}

			results := make(chan timedResult, 1)

			startTime := time.Now()

			go func() {
				release, err := controller.Acquire(
					context.Background(),
					2,
				)

				results <- timedResult{
					release: release,
					err:     err,
					elapsed: time.Since(startTime),
				}
			}()

			synctest.Wait()

			start := make(chan struct{})
			observations := make(chan error, 1)

			var wg sync.WaitGroup

			wg.Add(2)

			go func() {
				defer wg.Done()

				<-start

				observations <- controller.Observe(
					cooldown429("5"),
				)
			}()

			go func() {
				defer wg.Done()

				<-start

				initial()
			}()

			close(start)

			wg.Wait()

			if err := <-observations; err != nil {
				t.Fatal(err)
			}

			result := <-results

			if result.err != nil ||
				result.release == nil {
				t.Fatalf(
					"unexpected admission result: %v",
					result.err,
				)
			}

			if result.elapsed != 0 &&
				result.elapsed != 5*time.Second {
				result.release()

				t.Fatalf(
					"unexpected admission time: %s",
					result.elapsed,
				)
			}

			result.release()

			requireLifecycleClean(t, controller)

			// A fresh admission after Observe returns
			// must respect the effective cooldown.
			snapshot := requireAdmissionSnapshot(
				t,
				controller,
			)

			expected := snapshot.CooldownUntil.Sub(
				time.Now(),
			)

			if expected < 0 {
				expected = 0
			}

			before := time.Now()

			next := acquireTestAdmission(
				t,
				controller,
				2,
			)

			next()

			if elapsed := time.Since(before); elapsed !=
				expected {
				t.Fatalf(
					"wait=%s want=%s",
					elapsed,
					expected,
				)
			}

			requireLifecycleClean(t, controller)
		}
	})
}

// FT-005: many goroutines release the same permit.
//
// Exactly one release may restore capacity.
func TestAdmissionLifecycleConcurrentDuplicateRelease(
	t *testing.T,
) {
	const workers = 100

	controller := newTestAdmissionController(
		t,
		DefaultRateLimitConfig(),
	)

	first := acquireTestAdmission(
		t,
		controller,
		2,
	)

	second := acquireTestAdmission(
		t,
		controller,
		2,
	)

	start := make(chan struct{})

	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			first()
		}()
	}

	close(start)

	wg.Wait()

	snapshot := requireAdmissionSnapshot(
		t,
		controller,
	)

	if snapshot.InFlight != 1 ||
		snapshot.Queued != 0 {
		t.Fatalf(
			"duplicate release corrupted state: %+v",
			snapshot,
		)
	}

	// Releasing the first permit again must not
	// release the independently owned second permit.
	first()

	snapshot = requireAdmissionSnapshot(
		t,
		controller,
	)

	if snapshot.InFlight != 1 {
		t.Fatal("duplicate release affected another permit")
	}

	second()
	second()

	requireLifecycleClean(t, controller)

	next := acquireTestAdmission(
		t,
		controller,
		2,
	)

	next()

	requireLifecycleClean(t, controller)
}
