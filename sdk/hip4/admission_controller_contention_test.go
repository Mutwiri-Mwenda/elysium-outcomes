package hip4

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// FT-006: concurrent callers submit requests with
// different weights.
//
// Every successful admission must consume its assigned
// weight while respecting the concurrency limit.
func TestAdmissionContentionMixedWeights(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		controller := newTestAdmissionController(
			t,
			config,
		)

		weights := []int{2, 20, 2, 10, 40, 5}

		const workers = 100

		var active atomic.Int64
		var peak atomic.Int64
		var completed atomic.Int64
		var consumed atomic.Int64

		var expectedWeight int64

		for i := range workers {
			expectedWeight += int64(
				weights[i%len(weights)],
			)
		}

		start := make(chan struct{})

		var wg sync.WaitGroup

		startTime := time.Now()

		for i := range workers {
			weight := weights[i%len(weights)]

			wg.Add(1)

			go func(weight int) {
				defer wg.Done()

				<-start

				release, err := controller.Acquire(
					context.Background(),
					weight,
				)

				if err != nil {
					t.Error(err)
					return
				}

				defer release()

				consumed.Add(int64(weight))

				current := active.Add(1)

				for {
					previous := peak.Load()

					if current <= previous ||
						peak.CompareAndSwap(
							previous,
							current,
						) {
						break
					}
				}

				if current >
					int64(config.MaxConcurrentAttempts) {
					t.Error("concurrency capacity exceeded")
				}

				time.Sleep(100 * time.Millisecond)

				active.Add(-1)
				completed.Add(1)
			}(weight)
		}

		close(start)

		wg.Wait()

		if completed.Load() != workers {
			t.Fatalf(
				"completed=%d want=%d",
				completed.Load(),
				workers,
			)
		}

		if consumed.Load() != expectedWeight {
			t.Fatalf(
				"consumed=%d want=%d",
				consumed.Load(),
				expectedWeight,
			)
		}

		elapsed := time.Since(startTime).Seconds()

		allowed := float64(config.BurstWeight) +
			config.RefillRate()*elapsed

		if float64(consumed.Load()) >
			allowed+0.000001 {
			t.Fatalf(
				"weight envelope exceeded: consumed=%d allowed=%f",
				consumed.Load(),
				allowed,
			)
		}

		if peak.Load() >
			int64(config.MaxConcurrentAttempts) {
			t.Fatal("peak concurrency exceeded")
		}

		if active.Load() != 0 {
			t.Fatal("active execution count leaked")
		}

		requireLifecycleClean(t, controller)

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.Tokens < 0 ||
			snapshot.Tokens >
				float64(config.BurstWeight) {
			t.Fatalf(
				"invalid token balance: %f",
				snapshot.Tokens,
			)
		}
	})
}

// FT-007: saturate the queue, reject excess callers,
// drain accepted work, and confirm subsequent recovery.
func TestAdmissionContentionQueueRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		config.MaxConcurrentAttempts = 1
		config.MaxQueuedAttempts = 10

		controller := newTestAdmissionController(
			t,
			config,
		)

		const rounds = 10
		const excess = 20

		for range rounds {
			initial := acquireTestAdmission(
				t,
				controller,
				2,
			)

			results := make(
				chan error,
				config.MaxQueuedAttempts,
			)

			for range config.MaxQueuedAttempts {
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

			if snapshot.InFlight != 1 ||
				snapshot.Queued !=
					config.MaxQueuedAttempts {
				t.Fatalf(
					"queue not saturated: %+v",
					snapshot,
				)
			}

			before := snapshot.Tokens

			start := time.Now()

			var wg sync.WaitGroup

			var rejected atomic.Int64

			for range excess {
				wg.Add(1)

				go func() {
					defer wg.Done()

					release, err := controller.Acquire(
						context.Background(),
						2,
					)

					if release != nil {
						release()
						t.Error(
							"overloaded caller received permit",
						)
					}

					if !errors.Is(
						err,
						ErrAdmissionQueueFull,
					) {
						t.Errorf(
							"unexpected rejection: %v",
							err,
						)

						return
					}

					rejected.Add(1)
				}()
			}

			wg.Wait()

			if rejected.Load() != excess {
				t.Fatal("incorrect rejection count")
			}

			if time.Since(start) != 0 {
				t.Fatal("overload rejection was delayed")
			}

			snapshot = requireAdmissionSnapshot(
				t,
				controller,
			)

			if snapshot.Tokens != before {
				t.Fatal("rejected callers consumed tokens")
			}

			initial()

			for range config.MaxQueuedAttempts {
				if err := <-results; err != nil {
					t.Fatal(err)
				}
			}

			requireLifecycleClean(t, controller)

			// Confirm that new work is accepted after
			// the saturated queue has drained.
			next := acquireTestAdmission(
				t,
				controller,
				2,
			)

			next()

			requireLifecycleClean(t, controller)
		}
	})
}

// FT-008: multiple upstream observations extend a
// shared cooldown while many callers are waiting.
func TestAdmissionContentionCooldownExtensions(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		controller := newTestAdmissionController(
			t,
			config,
		)

		if err := controller.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		const workers = 100

		type result struct {
			err     error
			elapsed time.Duration
		}

		results := make(chan result, workers)

		start := time.Now()

		for range workers {
			go func() {
				release, err := controller.Acquire(
					context.Background(),
					2,
				)

				elapsed := time.Since(start)

				if release != nil {
					release()
				}

				results <- result{
					err:     err,
					elapsed: elapsed,
				}
			}()
		}

		synctest.Wait()

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.Queued != workers ||
			snapshot.InFlight != 0 {
			t.Fatalf(
				"incorrect initial state: %+v",
				snapshot,
			)
		}

		time.Sleep(2 * time.Second)

		// Effective expiration moves from t=5s
		// to t=12s.
		if err := controller.Observe(
			cooldown429("10"),
		); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		time.Sleep(3 * time.Second)

		// At t=5s, concurrently observe delays
		// from one to fifteen seconds.
		//
		// The maximum effective expiration must
		// become t=20s.
		const observers = 15

		var wg sync.WaitGroup

		for i := range observers {
			delay := i + 1

			wg.Add(1)

			go func(delay int) {
				defer wg.Done()

				err := controller.Observe(
					cooldown429(
						fmt.Sprintf("%d", delay),
					),
				)

				if err != nil {
					t.Error(err)
				}
			}(delay)
		}

		wg.Wait()

		synctest.Wait()

		snapshot = requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.CooldownUntil.Sub(start) !=
			20*time.Second {
			t.Fatalf(
				"unexpected cooldown expiration: %s",
				snapshot.CooldownUntil.Sub(start),
			)
		}

		if snapshot.InFlight != 0 ||
			snapshot.Queued != workers {
			t.Fatal("admission occurred during cooldown")
		}

		// A shorter observation cannot reduce
		// the effective expiration.
		if err := controller.Observe(
			cooldown429("1"),
		); err != nil {
			t.Fatal(err)
		}

		snapshot = requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.CooldownUntil.Sub(start) !=
			20*time.Second {
			t.Fatal("cooldown expiration regressed")
		}

		var earliest time.Duration
		var latest time.Duration

		for i := range workers {
			result := <-results

			if result.err != nil {
				t.Fatal(result.err)
			}

			if result.elapsed < 20*time.Second {
				t.Fatalf(
					"premature admission: %s",
					result.elapsed,
				)
			}

			if i == 0 ||
				result.elapsed < earliest {
				earliest = result.elapsed
			}

			if result.elapsed > latest {
				latest = result.elapsed
			}
		}

		if earliest != 20*time.Second {
			t.Fatalf(
				"unexpected first admission: %s",
				earliest,
			)
		}

		// 100 requests consume 200 weight units.
		// The full bucket provides 40 units.
		// Remaining 160 units require 10 seconds.
		if latest != 30*time.Second {
			t.Fatalf(
				"unexpected final admission: %s",
				latest,
			)
		}

		requireLifecycleClean(t, controller)
	})
}

// FT-009: repeatedly fill and cancel the entire
// admission queue without consuming request weight.
func TestAdmissionContentionCancellationRecovery(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		config.MaxConcurrentAttempts = 1
		config.MaxQueuedAttempts = 100

		controller := newTestAdmissionController(
			t,
			config,
		)

		const rounds = 10
		const workers = 100

		initial := acquireTestAdmission(
			t,
			controller,
			2,
		)

		for range rounds {
			ctx, cancel := context.WithCancel(
				context.Background(),
			)

			results := make(chan error, workers)

			for range workers {
				go func() {
					release, err := controller.Acquire(
						ctx,
						2,
					)

					if release != nil {
						release()
						t.Error(
							"unexpected admission",
						)
					}

					results <- err
				}()
			}

			synctest.Wait()

			snapshot := requireAdmissionSnapshot(
				t,
				controller,
			)

			if snapshot.Queued != workers ||
				snapshot.InFlight != 1 ||
				snapshot.Tokens != 38 {
				cancel()

				t.Fatalf(
					"unexpected waiting state: %+v",
					snapshot,
				)
			}

			cancel()

			for range workers {
				if err := <-results; !errors.Is(
					err,
					context.Canceled,
				) {
					t.Fatalf(
						"unexpected cancellation: %v",
						err,
					)
				}
			}

			snapshot = requireAdmissionSnapshot(
				t,
				controller,
			)

			if snapshot.Queued != 0 ||
				snapshot.InFlight != 1 ||
				snapshot.Tokens != 38 {
				t.Fatalf(
					"cancellation leaked resources: %+v",
					snapshot,
				)
			}
		}

		initial()

		requireLifecycleClean(t, controller)

		next := acquireTestAdmission(
			t,
			controller,
			20,
		)

		next()

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.Tokens != 18 {
			t.Fatalf(
				"unexpected final token balance: %f",
				snapshot.Tokens,
			)
		}

		requireLifecycleClean(t, controller)
	})
}

// FT-010: local admission failures must not be
// classified as retryable upstream failures.
func TestAdmissionContentionRetryClassification(
	t *testing.T,
) {
	tests := []struct {
		name string
		err  error
	}{
		{
			"invalid configuration",
			ErrInvalidRateLimitConfig,
		},
		{
			"invalid weight",
			ErrInvalidRequestWeight,
		},
		{
			"weight exceeds burst",
			ErrRequestWeightExceedsBurst,
		},
		{
			"queue full",
			ErrAdmissionQueueFull,
		},
		{
			"admission deadline",
			ErrAdmissionDeadline,
		},
		{
			"admission unavailable",
			ErrAdmissionUnavailable,
		},
		{
			"cooldown blocked",
			ErrCooldownBlocked,
		},
		{
			"unknown endpoint weight",
			ErrUnknownEndpointWeight,
		},
		{
			"dynamic endpoint weight",
			ErrDynamicEndpointWeight,
		},
		{
			"context cancelled",
			context.Canceled,
		},
		{
			"context deadline",
			context.DeadlineExceeded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if isRetryable(tt.err) {
				t.Fatalf(
					"local failure classified as retryable: %v",
					tt.err,
				)
			}

			wrapped := fmt.Errorf(
				"admission failed: %w",
				tt.err,
			)

			if isRetryable(wrapped) {
				t.Fatalf(
					"wrapped local failure classified as retryable: %v",
					wrapped,
				)
			}
		})
	}
}

// Verify that the retry executor itself stops after
// a local overload failure rather than merely testing
// the error classifier in isolation.
func TestAdmissionContentionNoRetryAmplification(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		config.MaxConcurrentAttempts = 1
		config.MaxQueuedAttempts = 0

		controller := newTestAdmissionController(
			t,
			config,
		)

		initial := acquireTestAdmission(
			t,
			controller,
			2,
		)

		defer initial()

		policy := DefaultRetryPolicy()
		budget := DefaultRetryBudget()

		attempts := 0

		start := time.Now()

		_, err := executeWithRetry(
			context.Background(),
			policy,
			budget,
			func(ctx context.Context) (int, error) {
				attempts++

				release, err := controller.Acquire(
					ctx,
					2,
				)

				if err != nil {
					return 0, err
				}

				defer release()

				return 1, nil
			},
		)

		if !errors.Is(err, ErrAdmissionQueueFull) {
			t.Fatalf(
				"unexpected execution result: %v",
				err,
			)
		}

		if attempts != 1 {
			t.Fatalf(
				"local overload triggered %d attempts",
				attempts,
			)
		}

		if time.Since(start) != 0 {
			t.Fatal("local overload triggered backoff")
		}

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 1 ||
			snapshot.Queued != 0 ||
			snapshot.Tokens != 38 {
			t.Fatalf(
				"overload consumed resources: %+v",
				snapshot,
			)
		}

		initial()

		requireLifecycleClean(t, controller)
	})
}
