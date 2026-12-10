package hip4

import (
	"math"
	"sync"
	"testing"
	"time"
)

func TestBackoffExponentialGrowth(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 10
	policy.JitterFraction = 0

	expected := []time.Duration{
		200 * time.Millisecond,
		400 * time.Millisecond,
		800 * time.Millisecond,
		1600 * time.Millisecond,
		3200 * time.Millisecond,
		5 * time.Second,
		5 * time.Second,
		5 * time.Second,
		5 * time.Second,
	}

	for i, want := range expected {
		retryNumber := i + 1

		got, err := calculateBackoff(
			policy,
			retryNumber,
			0.5,
		)
		if err != nil {
			t.Fatalf(
				"retry %d: %v",
				retryNumber,
				err,
			)
		}

		if got != want {
			t.Errorf(
				"retry %d: got %s, want %s",
				retryNumber,
				got,
				want,
			)
		}
	}
}

func TestBackoffJitterBoundaries(t *testing.T) {
	policy := DefaultRetryPolicy()

	tests := []struct {
		name   string
		retry  int
		sample float64
		want   time.Duration
	}{
		{
			name:   "first retry minimum",
			retry:  1,
			sample: 0,
			want:   160 * time.Millisecond,
		},
		{
			name:   "first retry midpoint",
			retry:  1,
			sample: 0.5,
			want:   200 * time.Millisecond,
		},
		{
			name:   "first retry maximum",
			retry:  1,
			sample: 1,
			want:   240 * time.Millisecond,
		},
		{
			name:   "second retry minimum",
			retry:  2,
			sample: 0,
			want:   320 * time.Millisecond,
		},
		{
			name:   "second retry midpoint",
			retry:  2,
			sample: 0.5,
			want:   400 * time.Millisecond,
		},
		{
			name:   "second retry maximum",
			retry:  2,
			sample: 1,
			want:   480 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := calculateBackoff(
				policy,
				tt.retry,
				tt.sample,
			)
			if err != nil {
				t.Fatal(err)
			}

			if got != tt.want {
				t.Fatalf(
					"got %s, want %s",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestBackoffMaximumEnforcement(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 10

	tests := []struct {
		name   string
		sample float64
		want   time.Duration
	}{
		{
			name:   "negative jitter at maximum",
			sample: 0,
			want:   4 * time.Second,
		},
		{
			name:   "midpoint at maximum",
			sample: 0.5,
			want:   5 * time.Second,
		},
		{
			name:   "positive jitter capped",
			sample: 1,
			want:   5 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := calculateBackoff(
				policy,
				9,
				tt.sample,
			)
			if err != nil {
				t.Fatal(err)
			}

			if got != tt.want {
				t.Fatalf(
					"got %s, want %s",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestBackoffJitterDisabled(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.JitterFraction = 0

	for _, sample := range []float64{
		0, 0.25, 0.5, 0.75, 1,
	} {
		got, err := calculateBackoff(
			policy,
			1,
			sample,
		)
		if err != nil {
			t.Fatal(err)
		}

		if got != policy.InitialBackoff {
			t.Fatalf(
				"jitter disabled: got %s, want %s",
				got,
				policy.InitialBackoff,
			)
		}
	}
}

func TestBackoffMaximumJitter(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.JitterFraction = 1

	tests := []struct {
		sample float64
		want   time.Duration
	}{
		{0, time.Nanosecond},
		{0.25, 100 * time.Millisecond},
		{0.5, 200 * time.Millisecond},
		{0.75, 300 * time.Millisecond},
		{1, 400 * time.Millisecond},
	}

	for _, tt := range tests {
		got, err := calculateBackoff(
			policy,
			1,
			tt.sample,
		)
		if err != nil {
			t.Fatal(err)
		}

		if got != tt.want {
			t.Errorf(
				"sample %f: got %s, want %s",
				tt.sample,
				got,
				tt.want,
			)
		}
	}
}

func TestBackoffConstantMultiplier(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 10
	policy.BackoffMultiplier = 1
	policy.JitterFraction = 0

	for retry := 1; retry < policy.MaxAttempts; retry++ {
		got, err := calculateBackoff(
			policy,
			retry,
			0.5,
		)
		if err != nil {
			t.Fatal(err)
		}

		if got != policy.InitialBackoff {
			t.Fatalf(
				"retry %d: expected constant delay, got %s",
				retry,
				got,
			)
		}
	}
}

func TestBackoffFractionalMultiplier(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 5
	policy.BackoffMultiplier = 1.5
	policy.JitterFraction = 0

	expected := []time.Duration{
		200 * time.Millisecond,
		300 * time.Millisecond,
		450 * time.Millisecond,
		675 * time.Millisecond,
	}

	for i, want := range expected {
		got, err := calculateBackoff(
			policy,
			i+1,
			0.5,
		)
		if err != nil {
			t.Fatal(err)
		}

		if got != want {
			t.Errorf(
				"retry %d: got %s, want %s",
				i+1,
				got,
				want,
			)
		}
	}
}

func TestBackoffInvalidRetryNumber(t *testing.T) {
	policy := DefaultRetryPolicy()

	tests := []int{
		-100,
		-1,
		0,
		3,
		4,
		100,
		math.MaxInt,
	}

	for _, retry := range tests {
		got, err := calculateBackoff(
			policy,
			retry,
			0.5,
		)

		if err == nil {
			t.Errorf(
				"retry number %d should be rejected",
				retry,
			)
		}

		if got != 0 {
			t.Error("invalid retry returned nonzero delay")
		}
	}
}

func TestBackoffRetriesDisabled(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 1

	got, err := calculateBackoff(
		policy,
		1,
		0.5,
	)

	if err == nil {
		t.Fatal("retry must be rejected when disabled")
	}

	if got != 0 {
		t.Fatal("expected zero delay")
	}
}

func TestBackoffInvalidRandomSample(t *testing.T) {
	policy := DefaultRetryPolicy()

	tests := []struct {
		name   string
		sample float64
	}{
		{"negative sample", -0.1},
		{"sample above one", 1.1},
		{"NaN", math.NaN()},
		{"positive infinity", math.Inf(1)},
		{"negative infinity", math.Inf(-1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := calculateBackoff(
				policy,
				1,
				tt.sample,
			)

			if err == nil {
				t.Fatal("invalid sample must be rejected")
			}

			if got != 0 {
				t.Fatal("expected zero delay")
			}
		})
	}
}

func TestBackoffInvalidPolicy(t *testing.T) {
	tests := []RetryPolicy{
		{},
		{
			MaxAttempts:       3,
			InitialBackoff:    -time.Second,
			MaxBackoff:        time.Second,
			BackoffMultiplier: 2,
			JitterFraction:    0.2,
		},
		{
			MaxAttempts:       3,
			InitialBackoff:    time.Second,
			MaxBackoff:        time.Second,
			BackoffMultiplier: math.NaN(),
			JitterFraction:    0.2,
		},
	}

	for _, policy := range tests {
		got, err := calculateBackoff(
			policy,
			1,
			0.5,
		)

		if err == nil {
			t.Fatal("invalid policy must be rejected")
		}

		if got != 0 {
			t.Fatal("expected zero delay")
		}
	}
}

func TestBackoffExtremeValidConfiguration(t *testing.T) {
	policy := RetryPolicy{
		MaxAttempts:       MaxAllowedAttempts,
		InitialBackoff:    MaxAllowedBackoff,
		MaxBackoff:        MaxAllowedBackoff,
		BackoffMultiplier: 10,
		JitterFraction:    1,
	}

	for retry := 1; retry < policy.MaxAttempts; retry++ {
		for _, sample := range []float64{0, 0.5, 1} {
			got, err := calculateBackoff(
				policy,
				retry,
				sample,
			)
			if err != nil {
				t.Fatal(err)
			}

			if got <= 0 || got > policy.MaxBackoff {
				t.Fatalf(
					"delay outside permitted bounds: %s",
					got,
				)
			}
		}
	}
}

func TestBackoffMinimumDuration(t *testing.T) {
	policy := RetryPolicy{
		MaxAttempts:       3,
		InitialBackoff:    time.Nanosecond,
		MaxBackoff:        time.Nanosecond,
		BackoffMultiplier: 2,
		JitterFraction:    1,
	}

	for _, sample := range []float64{
		0, 0.25, 0.5, 0.75, 1,
	} {
		got, err := calculateBackoff(
			policy,
			1,
			sample,
		)
		if err != nil {
			t.Fatal(err)
		}

		if got != time.Nanosecond {
			t.Fatalf(
				"got %s, want 1ns",
				got,
			)
		}
	}
}

func TestBackoffRandomizedBounds(t *testing.T) {
	policy := DefaultRetryPolicy()

	for i := 0; i < 1000; i++ {
		got, err := backoffDelay(policy, 1)
		if err != nil {
			t.Fatal(err)
		}

		minimum := 160 * time.Millisecond
		maximum := 240 * time.Millisecond

		if got < minimum || got > maximum {
			t.Fatalf(
				"random delay %s outside [%s, %s]",
				got,
				minimum,
				maximum,
			)
		}
	}
}

func TestBackoffConcurrentCalculation(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 10

	const workers = 100
	const iterations = 100

	var wg sync.WaitGroup

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				retry := i%(policy.MaxAttempts-1) + 1

				delay, err := backoffDelay(
					policy,
					retry,
				)
				if err != nil {
					t.Errorf(
						"unexpected error: %v",
						err,
					)
					return
				}

				if delay <= 0 ||
					delay > policy.MaxBackoff {
					t.Errorf(
						"invalid delay: %s",
						delay,
					)
					return
				}
			}
		}()
	}

	wg.Wait()
}

func TestBackoffInvariants(t *testing.T) {
	multipliers := []float64{
		1, 1.5, 2, 5, 10,
	}

	jitters := []float64{
		0, 0.2, 0.5, 1,
	}

	samples := []float64{
		0, 0.1, 0.25, 0.5, 0.75, 0.9, 1,
	}

	for _, multiplier := range multipliers {
		for _, jitter := range jitters {
			policy := DefaultRetryPolicy()
			policy.MaxAttempts = 10
			policy.BackoffMultiplier = multiplier
			policy.JitterFraction = jitter

			for _, sample := range samples {
				var previous time.Duration

				for retry := 1; retry < policy.MaxAttempts; retry++ {
					delay, err := calculateBackoff(
						policy,
						retry,
						sample,
					)
					if err != nil {
						t.Fatal(err)
					}

					if delay <= 0 {
						t.Fatal("delay must be positive")
					}

					if delay > policy.MaxBackoff {
						t.Fatal("delay exceeds maximum")
					}

					if delay < previous {
						t.Fatal(
							"delay decreased with fixed random sample",
						)
					}

					previous = delay
				}
			}
		}
	}
}

func FuzzCalculateBackoff(f *testing.F) {
	f.Add(3, 1, 2.0, 0.2, 0.5)
	f.Add(10, 9, 10.0, 1.0, 1.0)
	f.Add(1, 1, 1.0, 0.0, 0.0)
	f.Add(3, 2, 2.0, 0.2, 0.0)

	f.Fuzz(func(
		t *testing.T,
		attempts int,
		retry int,
		multiplier float64,
		jitter float64,
		sample float64,
	) {
		policy := DefaultRetryPolicy()
		policy.MaxAttempts = attempts
		policy.BackoffMultiplier = multiplier
		policy.JitterFraction = jitter

		delay, err := calculateBackoff(
			policy,
			retry,
			sample,
		)

		valid := policy.Validate() == nil &&
			retry >= 1 &&
			retry < attempts &&
			!math.IsNaN(sample) &&
			!math.IsInf(sample, 0) &&
			sample >= 0 &&
			sample <= 1

		if !valid {
			if err == nil {
				t.Fatal("invalid input was accepted")
			}

			if delay != 0 {
				t.Fatal("invalid input returned a delay")
			}

			return
		}

		if err != nil {
			t.Fatalf("valid input rejected: %v", err)
		}

		if delay <= 0 {
			t.Fatal("delay must be positive")
		}

		if delay > policy.MaxBackoff {
			t.Fatal("delay exceeds configured maximum")
		}
	})
}
