package hip4

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestSharedCooldownWaitInactive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		start := time.Now()

		if err := cooldown.Wait(
			context.Background(),
		); err != nil {
			t.Fatal(err)
		}

		if time.Since(start) != 0 {
			t.Fatal("inactive cooldown delayed caller")
		}
	})
}

func TestSharedCooldownWaitExpiration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		start := time.Now()

		if err := cooldown.Wait(
			context.Background(),
		); err != nil {
			t.Fatal(err)
		}

		if got := time.Since(start); got !=
			5*time.Second {
			t.Fatalf("waited=%s", got)
		}

		snapshot := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if snapshot.Remaining(time.Now()) != 0 {
			t.Fatal("expired cooldown remains active")
		}
	})
}

func TestSharedCooldownWaitExtension(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		go func() {
			time.Sleep(2 * time.Second)

			if err := cooldown.Observe(
				cooldown429("10"),
			); err != nil {
				t.Error(err)
			}
		}()

		start := time.Now()

		if err := cooldown.Wait(
			context.Background(),
		); err != nil {
			t.Fatal(err)
		}

		if got := time.Since(start); got !=
			12*time.Second {
			t.Fatalf("waited=%s want=12s", got)
		}
	})
}

func TestSharedCooldownWaitCancellation(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("10"),
		); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		go func() {
			time.Sleep(250 * time.Millisecond)

			cancel()
		}()

		start := time.Now()

		err := cooldown.Wait(ctx)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

		if time.Since(start) !=
			250*time.Millisecond {
			t.Fatal("cancellation was not prompt")
		}

		snapshot := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if snapshot.Remaining(time.Now()) !=
			9750*time.Millisecond {
			t.Fatal("cancellation changed shared cooldown")
		}
	})
}

func TestSharedCooldownWaitDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("10"),
		); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(
			context.Background(),
			time.Second,
		)
		defer cancel()

		start := time.Now()

		err := cooldown.Wait(ctx)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected error: %v", err)
		}

		if time.Since(start) != time.Second {
			t.Fatal("deadline was not respected")
		}

		snapshot := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if snapshot.Remaining(time.Now()) !=
			9*time.Second {
			t.Fatal("deadline shortened shared cooldown")
		}
	})
}

func TestSharedCooldownWaitNilContext(t *testing.T) {
	cooldown := newTestSharedCooldown(t)

	if err := cooldown.Wait(nil); err == nil {
		t.Fatal("nil context accepted")
	}
}

func TestSharedCooldownWaitAlreadyCancelled(
	t *testing.T,
) {
	cooldown := newTestSharedCooldown(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	err := cooldown.Wait(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSharedCooldownWaitBlockedTransition(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("10"),
		); err != nil {
			t.Fatal(err)
		}

		go func() {
			time.Sleep(time.Second)

			err := cooldown.Observe(
				cooldown429(
					"999999999999999999999999999",
				),
			)

			if !errors.Is(err, ErrCooldownBlocked) {
				t.Errorf("unexpected error: %v", err)
			}
		}()

		start := time.Now()

		err := cooldown.Wait(context.Background())

		if !errors.Is(err, ErrCooldownBlocked) {
			t.Fatalf("unexpected error: %v", err)
		}

		if time.Since(start) != time.Second {
			t.Fatal("blocked transition did not wake caller")
		}
	})
}

func TestSharedCooldownConcurrentExtensions(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		const workers = 100

		cooldown := newTestSharedCooldown(t)

		start := make(chan struct{})

		var wg sync.WaitGroup

		for i := 1; i <= workers; i++ {
			wg.Add(1)

			go func(seconds int) {
				defer wg.Done()

				<-start

				err := cooldown.Observe(
					cooldown429(
						strconv.Itoa(seconds),
					),
				)

				if err != nil {
					t.Error(err)
				}
			}(i)
		}

		close(start)

		wg.Wait()

		snapshot := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if got := snapshot.Remaining(time.Now()); got !=
			workers*time.Second {
			t.Fatalf(
				"remaining=%s want=%s",
				got,
				workers*time.Second,
			)
		}
	})
}

func TestSharedCooldownConcurrentWaiters(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		const workers = 100

		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		start := time.Now()

		var completed atomic.Int64

		var wg sync.WaitGroup

		for i := 0; i < workers; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				err := cooldown.Wait(
					context.Background(),
				)

				if err != nil {
					t.Error(err)
					return
				}

				if time.Since(start) !=
					12*time.Second {
					t.Error("waiter escaped cooldown")
				}

				completed.Add(1)
			}()
		}

		synctest.Wait()

		time.Sleep(2 * time.Second)

		if err := cooldown.Observe(
			cooldown429("10"),
		); err != nil {
			t.Fatal(err)
		}

		wg.Wait()

		if completed.Load() != workers {
			t.Fatal("not all waiters completed")
		}
	})
}

func TestSharedCooldownConcurrentCancellation(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		const workers = 100

		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("10"),
		); err != nil {
			t.Fatal(err)
		}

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

				err := cooldown.Wait(ctx)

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
			t.Fatal("not all waiters cancelled")
		}

		snapshot := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if snapshot.Remaining(time.Now()) !=
			10*time.Second {
			t.Fatal("cancellation corrupted cooldown")
		}
	})
}

func TestSharedCooldownConcurrentObservationAndSnapshot(
	t *testing.T,
) {
	const workers = 100
	const iterations = 100

	cooldown := newTestSharedCooldown(t)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(worker int) {
			defer wg.Done()

			var previous time.Time

			for j := 0; j < iterations; j++ {
				header := strconv.Itoa(
					1 + (worker+j)%100,
				)

				if err := cooldown.Observe(
					cooldown429(header),
				); err != nil {
					t.Error(err)
					return
				}

				snapshot, err := cooldown.Snapshot()

				if err != nil {
					t.Error(err)
					return
				}

				if snapshot.Until.Before(previous) {
					t.Error("cooldown deadline regressed")
				}

				if snapshot.Blocked {
					t.Error("unexpected blocked state")
				}

				previous = snapshot.Until
			}
		}(i)
	}

	wg.Wait()
}

func TestSharedCooldownNormalizedFallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)
		now := time.Now()
		fallback := DefaultRateLimitConfig().MaxSharedCooldown
		if err := cooldown.Observe(duplicateCooldown429(now, "invalid", "1")); err != nil {
			t.Fatal(err)
		}
		if got := requireCooldownSnapshot(t, cooldown).Until; !got.Equal(now.Add(fallback)) {
			t.Fatalf("malformed fallback deadline = %v, want %v", got, now.Add(fallback))
		}
		if err := cooldown.Observe(duplicateCooldown429(now, "120", "invalid")); err != nil {
			t.Fatal(err)
		}
		if got := requireCooldownSnapshot(t, cooldown).Until; !got.Equal(now.Add(120 * time.Second)) {
			t.Fatalf("valid delay shortened by fallback: %v", got)
		}
	})
}
