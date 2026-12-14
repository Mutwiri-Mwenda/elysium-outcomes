package hip4

import (
	"context"
	"errors"
	"testing"
)

// FT-012A: measure construction cost independently.
func BenchmarkAdmissionControllerConstruction(
	b *testing.B,
) {
	config := DefaultRateLimitConfig()

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		controller, err := newAdmissionController(
			config,
		)

		if err != nil {
			b.Fatal(err)
		}

		if controller == nil {
			b.Fatal("nil controller")
		}
	}
}

// FT-012B: measure uncontended admission and release.
//
// Each controller starts with 40 tokens. Twenty
// two-unit admissions can therefore execute without
// waiting for refill.
//
// Controller construction is excluded from timing.
func BenchmarkAdmissionControllerImmediateLifecycle(
	b *testing.B,
) {
	config := DefaultRateLimitConfig()

	ctx := context.Background()

	const batchSize = 20

	b.ReportAllocs()
	b.ResetTimer()

	completed := 0

	for completed < b.N {
		b.StopTimer()

		controller, err := newAdmissionController(
			config,
		)

		if err != nil {
			b.Fatal(err)
		}

		remaining := b.N - completed

		count := min(batchSize, remaining)

		b.StartTimer()

		for range count {
			release, err := controller.Acquire(
				ctx,
				2,
			)

			if err != nil {
				b.Fatal(err)
			}

			release()

			completed++
		}
	}
}

// FT-012C: measure concurrent overload rejection.
//
// Hold the only concurrency permit and disable
// queueing so all benchmark callers are rejected
// without consuming request weight.
func BenchmarkAdmissionControllerParallelRejection(
	b *testing.B,
) {
	config := DefaultRateLimitConfig()

	config.MaxConcurrentAttempts = 1
	config.MaxQueuedAttempts = 0

	controller, err := newAdmissionController(
		config,
	)

	if err != nil {
		b.Fatal(err)
	}

	ctx := context.Background()

	initial, err := controller.Acquire(
		ctx,
		2,
	)

	if err != nil {
		b.Fatal(err)
	}

	defer initial()

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			release, err := controller.Acquire(
				ctx,
				2,
			)

			if release != nil {
				release()

				b.Error(
					"overloaded request received permit",
				)

				return
			}

			if !errors.Is(
				err,
				ErrAdmissionQueueFull,
			) {
				b.Errorf(
					"unexpected admission error: %v",
					err,
				)

				return
			}
		}
	})

	b.StopTimer()

	snapshot, err := controller.Snapshot()

	if err != nil {
		b.Fatal(err)
	}

	if snapshot.InFlight != 1 ||
		snapshot.Queued != 0 {
		b.Fatalf(
			"unexpected controller state: %+v",
			snapshot,
		)
	}
}

// FT-012D: measure concurrent snapshot access.
//
// Snapshot collection should not modify admission
// state or allocate unbounded resources.
func BenchmarkAdmissionControllerParallelSnapshot(
	b *testing.B,
) {
	controller, err := newAdmissionController(
		DefaultRateLimitConfig(),
	)

	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			snapshot, err := controller.Snapshot()

			if err != nil {
				b.Error(err)
				return
			}

			if snapshot.InFlight != 0 ||
				snapshot.Queued != 0 {
				b.Error(
					"unexpected controller state",
				)

				return
			}
		}
	})
}
