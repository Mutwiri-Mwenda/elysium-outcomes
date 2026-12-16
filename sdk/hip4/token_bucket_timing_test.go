package hip4

import (
	"context"
	"errors"
	"sort"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func exhaustTestTokenBucket(
	t *testing.T,
	bucket *tokenBucket,
) {
	t.Helper()

	ok, err := bucket.TryAcquire(
		bucket.Config().BurstWeight,
	)

	if err != nil || !ok {
		t.Fatalf("failed to exhaust bucket: %v", err)
	}
}

func TestTokenBucketRefill(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)

		exhaustTestTokenBucket(t, bucket)

		time.Sleep(500 * time.Millisecond)

		ok, err := bucket.TryAcquire(8)

		if err != nil || !ok {
			t.Fatal("expected eight refilled tokens")
		}

		ok, err = bucket.TryAcquire(1)

		if err != nil || ok {
			t.Fatal("refill exceeded expected capacity")
		}
	})
}

func TestTokenBucketRefillCapacityBound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)

		exhaustTestTokenBucket(t, bucket)

		time.Sleep(time.Hour)

		ok, err := bucket.TryAcquire(40)

		if err != nil || !ok {
			t.Fatal("expected fully refilled bucket")
		}

		ok, err = bucket.TryAcquire(1)

		if err != nil || ok {
			t.Fatal("bucket exceeded maximum capacity")
		}
	})
}

func TestTokenBucketWeightedWaiting(t *testing.T) {
	tests := []struct {
		name   string
		weight int
		want   time.Duration
	}{
		{
			name:   "single token",
			weight: 1,
			want:   62500 * time.Microsecond,
		},
		{
			name:   "order book",
			weight: 2,
			want:   125 * time.Millisecond,
		},
		{
			name:   "metadata",
			weight: 20,
			want:   1250 * time.Millisecond,
		},
		{
			name:   "full burst",
			weight: 40,
			want:   2500 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				bucket := newTestTokenBucket(t)

				exhaustTestTokenBucket(t, bucket)

				start := time.Now()

				err := bucket.Acquire(
					context.Background(),
					tt.weight,
				)

				if err != nil {
					t.Fatal(err)
				}

				elapsed := time.Since(start)

				if elapsed != tt.want {
					t.Fatalf(
						"wait=%s want=%s",
						elapsed,
						tt.want,
					)
				}
			})
		})
	}
}

func TestTokenBucketDeadlineAdmissionRejected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)

		exhaustTestTokenBucket(t, bucket)

		ctx, cancel := context.WithTimeout(
			context.Background(),
			100*time.Millisecond,
		)
		defer cancel()

		start := time.Now()

		err := bucket.Acquire(ctx, 20)

		if !errors.Is(err, ErrAdmissionDeadline) {
			t.Fatalf("unexpected error: %v", err)
		}

		if elapsed := time.Since(start); elapsed != 0 {
			t.Fatalf(
				"impossible admission waited %s",
				elapsed,
			)
		}

		if ctx.Err() != nil {
			t.Fatal("caller context unexpectedly expired")
		}
	})
}

func TestTokenBucketDeadlineRejectionPreservesCapacity(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)

		exhaustTestTokenBucket(t, bucket)

		ctx, cancel := context.WithTimeout(
			context.Background(),
			100*time.Millisecond,
		)
		defer cancel()

		err := bucket.Acquire(ctx, 20)

		if !errors.Is(err, ErrAdmissionDeadline) {
			t.Fatalf("unexpected error: %v", err)
		}

		time.Sleep(1250 * time.Millisecond)

		ok, err := bucket.TryAcquire(20)

		if err != nil || !ok {
			t.Fatal("rejected reservation consumed capacity")
		}
	})
}

func TestTokenBucketSufficientDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)

		exhaustTestTokenBucket(t, bucket)

		ctx, cancel := context.WithTimeout(
			context.Background(),
			2*time.Second,
		)
		defer cancel()

		start := time.Now()

		if err := bucket.Acquire(ctx, 20); err != nil {
			t.Fatal(err)
		}

		if elapsed := time.Since(start); elapsed !=
			1250*time.Millisecond {
			t.Fatalf("unexpected wait: %s", elapsed)
		}
	})
}

func TestTokenBucketCancellationDuringWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)

		exhaustTestTokenBucket(t, bucket)

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		result := make(chan error, 1)

		start := time.Now()

		go func() {
			result <- bucket.Acquire(ctx, 20)
		}()

		synctest.Wait()

		time.Sleep(100 * time.Millisecond)

		cancel()

		err := <-result

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

		if elapsed := time.Since(start); elapsed !=
			100*time.Millisecond {
			t.Fatalf(
				"cancellation completed after %s",
				elapsed,
			)
		}
	})
}

func TestTokenBucketCancelledReservationRestored(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)

		exhaustTestTokenBucket(t, bucket)

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		result := make(chan error, 1)

		go func() {
			result <- bucket.Acquire(ctx, 20)
		}()

		synctest.Wait()

		time.Sleep(250 * time.Millisecond)

		cancel()

		if err := <-result; !errors.Is(
			err,
			context.Canceled,
		) {
			t.Fatalf("unexpected error: %v", err)
		}

		ok, err := bucket.TryAcquire(4)

		if err != nil || !ok {
			t.Fatal("cancelled reservation was not restored")
		}

		ok, err = bucket.TryAcquire(1)

		if err != nil || ok {
			t.Fatal("reservation restoration created excess capacity")
		}
	})
}

func TestTokenBucketFailedTryDoesNotReserve(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)

		exhaustTestTokenBucket(t, bucket)

		for i := 0; i < 100; i++ {
			ok, err := bucket.TryAcquire(20)

			if err != nil || ok {
				t.Fatal("unexpected immediate admission")
			}
		}

		time.Sleep(1250 * time.Millisecond)

		ok, err := bucket.TryAcquire(20)

		if err != nil || !ok {
			t.Fatal("failed attempts reserved future capacity")
		}
	})
}

func TestTokenBucketConcurrentWeightedWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)

		exhaustTestTokenBucket(t, bucket)

		const workers = 20

		start := time.Now()

		results := make(chan time.Duration, workers)

		var wg sync.WaitGroup

		for i := 0; i < workers; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				err := bucket.Acquire(
					context.Background(),
					2,
				)

				if err != nil {
					t.Error(err)
					return
				}

				results <- time.Since(start)
			}()
		}

		wg.Wait()
		close(results)

		var times []time.Duration

		for elapsed := range results {
			times = append(times, elapsed)
		}

		if len(times) != workers {
			t.Fatalf(
				"completed=%d want=%d",
				len(times),
				workers,
			)
		}

		sort.Slice(times, func(i, j int) bool {
			return times[i] < times[j]
		})

		for i, elapsed := range times {
			expected := time.Duration(i+1) *
				125 * time.Millisecond

			if elapsed != expected {
				t.Fatalf(
					"admission %d: elapsed=%s want=%s",
					i+1,
					elapsed,
					expected,
				)
			}
		}
	})
}

func TestTokenBucketSixtySecondEnvelope(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)

		start := time.Now()

		const weight = 2
		const requests = 500

		for i := 0; i < requests; i++ {
			err := bucket.Acquire(
				context.Background(),
				weight,
			)

			if err != nil {
				t.Fatal(err)
			}

			elapsed := time.Since(start)

			consumed := float64((i + 1) * weight)

			envelope := float64(
				bucket.Config().BurstWeight,
			) + bucket.Config().RefillRate()*
				elapsed.Seconds()

			if consumed > envelope+0.000001 {
				t.Fatalf(
					"envelope violated: consumed=%f allowed=%f",
					consumed,
					envelope,
				)
			}
		}

		if elapsed := time.Since(start); elapsed !=
			time.Minute {
			t.Fatalf(
				"elapsed=%s want=%s",
				elapsed,
				time.Minute,
			)
		}

		ok, err := bucket.TryAcquire(1)

		if err != nil || ok {
			t.Fatal("admission exceeded 60-second envelope")
		}

		t.Logf(
			"admitted %d requests consuming %d weight in %s",
			requests,
			requests*weight,
			time.Since(start),
		)
	})
}
