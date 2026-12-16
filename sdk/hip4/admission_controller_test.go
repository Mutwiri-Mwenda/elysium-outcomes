package hip4

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func newTestAdmissionController(
	t *testing.T,
	config RateLimitConfig,
) *admissionController {
	t.Helper()

	controller, err := newAdmissionController(config)
	if err != nil {
		t.Fatal(err)
	}

	return controller
}

func requireAdmissionSnapshot(
	t *testing.T,
	controller *admissionController,
) admissionSnapshot {
	t.Helper()

	snapshot, err := controller.Snapshot()
	if err != nil {
		t.Fatal(err)
	}

	return snapshot
}

func acquireTestAdmission(
	t *testing.T,
	controller *admissionController,
	weight int,
) func() {
	t.Helper()

	release, err := controller.Acquire(
		context.Background(),
		weight,
	)

	if err != nil {
		t.Fatal(err)
	}

	if release == nil {
		t.Fatal("missing release function")
	}

	return release
}

func TestAdmissionControllerConfiguration(t *testing.T) {
	config := DefaultRateLimitConfig()

	config.WeightPerMinute = 0

	controller, err := newAdmissionController(config)

	if controller != nil ||
		!errors.Is(err, ErrInvalidRateLimitConfig) {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestAdmissionControllerConfigurationIsolation(
	t *testing.T,
) {
	config := DefaultRateLimitConfig()

	controller := newTestAdmissionController(
		t,
		config,
	)

	config.MaxQueuedAttempts = 1

	if controller.Config().MaxQueuedAttempts !=
		DefaultMaxQueuedAttempts {
		t.Fatal("configuration was not isolated")
	}
}

func TestAdmissionControllerInitiallyEmpty(
	t *testing.T,
) {
	controller := newTestAdmissionController(
		t,
		DefaultRateLimitConfig(),
	)

	snapshot := requireAdmissionSnapshot(
		t,
		controller,
	)

	if snapshot.InFlight != 0 ||
		snapshot.Queued != 0 ||
		snapshot.Blocked ||
		snapshot.Tokens != DefaultBurstWeight ||
		!snapshot.CooldownUntil.IsZero() {
		t.Fatalf("unexpected initial state: %+v", snapshot)
	}
}

func TestAdmissionControllerImmediateAdmission(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		start := time.Now()

		release := acquireTestAdmission(
			t,
			controller,
			20,
		)

		defer release()

		if time.Since(start) != 0 {
			t.Fatal("immediate admission waited")
		}

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 1 ||
			snapshot.Queued != 0 ||
			snapshot.Tokens != 20 {
			t.Fatalf("unexpected state: %+v", snapshot)
		}
	})
}

func TestAdmissionControllerReleaseDoesNotRefund(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		release := acquireTestAdmission(
			t,
			controller,
			20,
		)

		release()
		release()

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 0 ||
			snapshot.Tokens != 20 {
			t.Fatalf("unexpected state: %+v", snapshot)
		}
	})
}

func TestAdmissionControllerInvalidWeight(
	t *testing.T,
) {
	controller := newTestAdmissionController(
		t,
		DefaultRateLimitConfig(),
	)

	tests := []struct {
		weight int
		want   error
	}{
		{0, ErrInvalidRequestWeight},
		{-1, ErrInvalidRequestWeight},
		{41, ErrRequestWeightExceedsBurst},
	}

	for _, tt := range tests {
		release, err := controller.Acquire(
			context.Background(),
			tt.weight,
		)

		if release != nil ||
			!errors.Is(err, tt.want) {
			t.Fatalf(
				"weight=%d unexpected error: %v",
				tt.weight,
				err,
			)
		}
	}

	snapshot := requireAdmissionSnapshot(
		t,
		controller,
	)

	if snapshot.InFlight != 0 ||
		snapshot.Queued != 0 ||
		snapshot.Tokens != DefaultBurstWeight {
		t.Fatal("invalid weight consumed resources")
	}
}

func TestAdmissionControllerNilContext(t *testing.T) {
	controller := newTestAdmissionController(
		t,
		DefaultRateLimitConfig(),
	)

	var nilContext context.Context
	release, err := controller.Acquire(nilContext, 2)

	if release != nil || err == nil {
		t.Fatal("nil context accepted")
	}
}

func TestAdmissionControllerUninitialized(
	t *testing.T,
) {
	var nilController *admissionController
	var zeroController admissionController

	for _, controller := range []*admissionController{
		nilController,
		&zeroController,
	} {
		release, err := controller.Acquire(
			context.Background(),
			2,
		)

		if release != nil ||
			!errors.Is(err, ErrAdmissionUnavailable) {
			t.Fatalf("unexpected acquire error: %v", err)
		}

		_, err = controller.Snapshot()

		if !errors.Is(err, ErrAdmissionUnavailable) {
			t.Fatalf("unexpected snapshot error: %v", err)
		}

		err = controller.Observe(cooldown429("5"))

		if !errors.Is(err, ErrAdmissionUnavailable) {
			t.Fatalf("unexpected observe error: %v", err)
		}
	}
}

func TestAdmissionControllerAlreadyCancelled(
	t *testing.T,
) {
	controller := newTestAdmissionController(
		t,
		DefaultRateLimitConfig(),
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	release, err := controller.Acquire(ctx, 2)

	if release != nil ||
		!errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected result: %v", err)
	}

	snapshot := requireAdmissionSnapshot(
		t,
		controller,
	)

	if snapshot.InFlight != 0 ||
		snapshot.Queued != 0 {
		t.Fatal("cancelled request retained resources")
	}
}

func TestAdmissionControllerZeroQueue(
	t *testing.T,
) {
	config := DefaultRateLimitConfig()

	config.MaxConcurrentAttempts = 1
	config.MaxQueuedAttempts = 0

	controller := newTestAdmissionController(
		t,
		config,
	)

	release := acquireTestAdmission(
		t,
		controller,
		2,
	)

	defer release()

	next, err := controller.Acquire(
		context.Background(),
		2,
	)

	if next != nil ||
		!errors.Is(err, ErrAdmissionQueueFull) {
		t.Fatalf("unexpected result: %v", err)
	}

	snapshot := requireAdmissionSnapshot(
		t,
		controller,
	)

	if snapshot.InFlight != 1 ||
		snapshot.Queued != 0 {
		t.Fatal("zero queue retained waiting work")
	}
}

func TestAdmissionControllerTokenRefill(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		release := acquireTestAdmission(
			t,
			controller,
			40,
		)

		release()

		start := time.Now()

		next := acquireTestAdmission(
			t,
			controller,
			20,
		)

		defer next()

		if elapsed := time.Since(start); elapsed !=
			1250*time.Millisecond {
			t.Fatalf("unexpected token wait: %s", elapsed)
		}
	})
}

func TestAdmissionControllerWaitingHoldsNoPermit(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		release := acquireTestAdmission(
			t,
			controller,
			40,
		)

		release()

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		results := make(chan error, 1)

		go func() {
			permit, err := controller.Acquire(ctx, 20)

			if permit != nil {
				permit()
			}

			results <- err
		}()

		synctest.Wait()

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 0 ||
			snapshot.Queued != 1 ||
			snapshot.Tokens != 0 {
			t.Fatalf("unexpected state: %+v", snapshot)
		}

		cancel()

		if err := <-results; !errors.Is(
			err,
			context.Canceled,
		) {
			t.Fatalf("unexpected error: %v", err)
		}

		snapshot = requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 0 ||
			snapshot.Queued != 0 ||
			snapshot.Tokens != 0 {
			t.Fatal("cancellation leaked resources")
		}
	})
}

func TestAdmissionControllerWaitingHoldsNoTokens(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		config.MaxConcurrentAttempts = 1

		controller := newTestAdmissionController(
			t,
			config,
		)

		release := acquireTestAdmission(
			t,
			controller,
			2,
		)

		defer release()

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		results := make(chan error, 1)

		go func() {
			permit, err := controller.Acquire(ctx, 20)

			if permit != nil {
				permit()
			}

			results <- err
		}()

		synctest.Wait()

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 1 ||
			snapshot.Queued != 1 ||
			snapshot.Tokens != 38 {
			t.Fatalf("unexpected state: %+v", snapshot)
		}

		cancel()

		if err := <-results; !errors.Is(
			err,
			context.Canceled,
		) {
			t.Fatalf("unexpected error: %v", err)
		}

		snapshot = requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.Queued != 0 ||
			snapshot.Tokens != 38 {
			t.Fatal("waiting request consumed tokens")
		}
	})
}

func TestAdmissionControllerConcurrencyWakeup(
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

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 1 ||
			snapshot.Queued != 1 {
			t.Fatal("incorrect waiting state")
		}

		start := time.Now()

		first()

		if err := <-results; err != nil {
			t.Fatal(err)
		}

		if time.Since(start) != 0 {
			t.Fatal("permit release notification was delayed")
		}

		snapshot = requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 0 ||
			snapshot.Queued != 0 {
			t.Fatal("resources leaked")
		}
	})
}

func TestAdmissionControllerCooldownWait(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		if err := controller.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		start := time.Now()

		release := acquireTestAdmission(
			t,
			controller,
			2,
		)

		defer release()

		if time.Since(start) != 5*time.Second {
			t.Fatal("incorrect cooldown wait")
		}
	})
}

func TestAdmissionControllerCooldownExtension(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		controller := newTestAdmissionController(
			t,
			DefaultRateLimitConfig(),
		)

		if err := controller.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		go func() {
			time.Sleep(2 * time.Second)

			if err := controller.Observe(
				cooldown429("10"),
			); err != nil {
				t.Error(err)
			}
		}()

		start := time.Now()

		release := acquireTestAdmission(
			t,
			controller,
			2,
		)

		defer release()

		if time.Since(start) != 12*time.Second {
			t.Fatal("cooldown extension was not honored")
		}
	})
}

func TestAdmissionControllerCooldownDeadline(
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

		ctx, cancel := context.WithTimeout(
			context.Background(),
			time.Second,
		)
		defer cancel()

		start := time.Now()

		release, err := controller.Acquire(ctx, 2)

		if release != nil ||
			!errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected result: %v", err)
		}

		if time.Since(start) != time.Second {
			t.Fatal("deadline was not respected")
		}

		snapshot := requireAdmissionSnapshot(
			t,
			controller,
		)

		if snapshot.InFlight != 0 ||
			snapshot.Queued != 0 ||
			snapshot.Tokens != DefaultBurstWeight {
			t.Fatal("deadline leaked resources")
		}

		if time.Until(snapshot.CooldownUntil) != 59*time.Second {
			t.Fatal("caller deadline shortened cooldown")
		}
	})
}

func TestAdmissionControllerBlockedState(
	t *testing.T,
) {
	controller := newTestAdmissionController(
		t,
		DefaultRateLimitConfig(),
	)

	err := controller.Observe(
		cooldown429("999999999999999999999999999"),
	)

	if !errors.Is(err, ErrCooldownBlocked) {
		t.Fatalf("unexpected error: %v", err)
	}

	release, err := controller.Acquire(
		context.Background(),
		2,
	)

	if release != nil ||
		!errors.Is(err, ErrCooldownBlocked) {
		t.Fatalf("unexpected result: %v", err)
	}

	snapshot := requireAdmissionSnapshot(
		t,
		controller,
	)

	if !snapshot.Blocked ||
		snapshot.InFlight != 0 ||
		snapshot.Queued != 0 {
		t.Fatal("incorrect blocked state")
	}
}
