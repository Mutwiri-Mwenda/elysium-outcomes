package hip4

import (
	"context"
	"math"
	"sort"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const admissionTokenTolerance = 0.000001

func requireInvariantTokens(
	t *testing.T,
	controller *admissionController,
	expected float64,
) {
	t.Helper()

	snapshot := requireAdmissionSnapshot(
		t,
		controller,
	)

	if math.IsNaN(snapshot.Tokens) ||
		math.IsInf(snapshot.Tokens, 0) ||
		math.Abs(snapshot.Tokens-expected) >
			admissionTokenTolerance {
		t.Fatalf(
			"token accounting mismatch: got=%.9f want=%.9f",
			snapshot.Tokens,
			expected,
		)
	}
}

// FT-011A: independently verify exact mixed-weight
// debits without allowing time to advance.
func TestAdmissionInvariantExactMixedWeightDebits(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		controller := newTestAdmissionController(
			t,
			config,
		)

		weights := []int{
			2,
			20,
			5,
			1,
			10,
			2,
		}

		expected := float64(config.BurstWeight)

		start := time.Now()

		requireInvariantTokens(
			t,
			controller,
			expected,
		)

		for _, weight := range weights {
			before := expected

			release := acquireTestAdmission(
				t,
				controller,
				weight,
			)

			expected -= float64(weight)

			requireInvariantTokens(
				t,
				controller,
				expected,
			)

			snapshot := requireAdmissionSnapshot(
				t,
				controller,
			)

			if snapshot.InFlight != 1 {
				t.Fatalf(
					"unexpected in-flight count: %d",
					snapshot.InFlight,
				)
			}

			actualDebit := before - snapshot.Tokens

			if math.Abs(
				actualDebit-float64(weight),
			) > admissionTokenTolerance {
				t.Fatalf(
					"weight=%d actual debit=%f",
					weight,
					actualDebit,
				)
			}

			release()
			release()

			// Release must never refund tokens.
			requireInvariantTokens(
				t,
				controller,
				expected,
			)

			requireLifecycleClean(
				t,
				controller,
			)
		}

		if time.Since(start) != 0 {
			t.Fatal("unexpected virtual time advancement")
		}

		if expected != 0 {
			t.Fatalf(
				"test workload did not drain bucket: %f",
				expected,
			)
		}

		requireInvariantTokens(
			t,
			controller,
			0,
		)
	})
}

// FT-011B: compare controller state against an
// independent mathematical refill/debit model.
func TestAdmissionInvariantIndependentAccounting(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		controller := newTestAdmissionController(
			t,
			config,
		)

		type step struct {
			wait   time.Duration
			weight int
		}

		steps := []step{
			{0, 20},
			{125 * time.Millisecond, 2},
			{250 * time.Millisecond, 10},
			{500 * time.Millisecond, 5},
			{time.Second, 20},
			{3 * time.Second, 40},
			{125 * time.Millisecond, 2},
			{625 * time.Millisecond, 10},
			{2500 * time.Millisecond, 1},
			{0, 39},
		}

		expected := float64(config.BurstWeight)

		for round := range 100 {
			for index, step := range steps {
				time.Sleep(step.wait)

				expected = math.Min(
					float64(config.BurstWeight),
					expected+
						config.RefillRate()*
							step.wait.Seconds(),
				)

				requireInvariantTokens(
					t,
					controller,
					expected,
				)

				if expected < float64(step.weight) {
					t.Fatalf(
						"invalid test workload: round=%d step=%d",
						round,
						index,
					)
				}

				before := time.Now()

				release := acquireTestAdmission(
					t,
					controller,
					step.weight,
				)

				if time.Since(before) != 0 {
					t.Fatalf(
						"unexpected admission delay: round=%d step=%d",
						round,
						index,
					)
				}

				expected -= float64(step.weight)

				requireInvariantTokens(
					t,
					controller,
					expected,
				)

				release()

				requireInvariantTokens(
					t,
					controller,
					expected,
				)

				requireLifecycleClean(
					t,
					controller,
				)
			}

			// Restore a full bucket between rounds.
			time.Sleep(3 * time.Second)

			expected = math.Min(
				float64(config.BurstWeight),
				expected+
					config.RefillRate()*3,
			)

			requireInvariantTokens(
				t,
				controller,
				expected,
			)
		}
	})
}

type invariantAdmissionEvent struct {
	at     time.Duration
	weight int
}

// Verify all contiguous event intervals.
//
// For an interval containing admissions from i to j:
//
//	sum(weight[i:j+1]) <= burst + rate*(t[j]-t[i])
//
// Events at the same timestamp are included together
// when the interval spans the complete timestamp group.
func requireRollingAdmissionEnvelope(
	t *testing.T,
	events []invariantAdmissionEvent,
	burst int,
	refillRate float64,
) int {
	t.Helper()

	sort.SliceStable(
		events,
		func(i, j int) bool {
			return events[i].at < events[j].at
		},
	)

	checked := 0

	for i := range events {
		var consumed int

		for j := i; j < len(events); j++ {
			consumed += events[j].weight

			duration := events[j].at -
				events[i].at

			allowed := float64(burst) +
				refillRate*duration.Seconds()

			if float64(consumed) >
				allowed+admissionTokenTolerance {
				t.Fatalf(
					"rolling envelope violated: "+
						"start=%s end=%s "+
						"consumed=%d allowed=%.9f",
					events[i].at,
					events[j].at,
					consumed,
					allowed,
				)
			}

			checked++
		}
	}

	return checked
}

// FT-011C: check the weighted envelope across every
// contiguous interval of recorded concurrent admissions.
func TestAdmissionInvariantRollingEnvelope(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		controller := newTestAdmissionController(
			t,
			config,
		)

		weights := []int{
			2,
			20,
			2,
			10,
			40,
			5,
		}

		const workers = 100

		events := make(
			chan invariantAdmissionEvent,
			workers,
		)

		failures := make(chan error, workers)

		start := make(chan struct{})

		startTime := time.Now()

		var wg sync.WaitGroup

		expectedWeight := 0

		for i := range workers {
			weight := weights[i%len(weights)]

			expectedWeight += weight

			wg.Add(1)

			go func(weight int) {
				defer wg.Done()

				<-start

				release, err := controller.Acquire(
					context.Background(),
					weight,
				)

				if err != nil {
					failures <- err
					return
				}

				defer release()

				events <- invariantAdmissionEvent{
					at:     time.Since(startTime),
					weight: weight,
				}

				time.Sleep(
					100 * time.Millisecond,
				)
			}(weight)
		}

		close(start)

		wg.Wait()

		close(events)
		close(failures)

		for err := range failures {
			t.Error(err)
		}

		if t.Failed() {
			return
		}

		recorded := make(
			[]invariantAdmissionEvent,
			0,
			workers,
		)

		actualWeight := 0

		for event := range events {
			recorded = append(recorded, event)

			actualWeight += event.weight
		}

		if len(recorded) != workers {
			t.Fatalf(
				"recorded=%d want=%d",
				len(recorded),
				workers,
			)
		}

		if actualWeight != expectedWeight {
			t.Fatalf(
				"recorded weight=%d want=%d",
				actualWeight,
				expectedWeight,
			)
		}

		checked := requireRollingAdmissionEnvelope(
			t,
			recorded,
			config.BurstWeight,
			config.RefillRate(),
		)

		expectedIntervals := workers *
			(workers + 1) / 2

		if checked != expectedIntervals {
			t.Fatalf(
				"intervals=%d want=%d",
				checked,
				expectedIntervals,
			)
		}

		requireLifecycleClean(t, controller)
	})
}
