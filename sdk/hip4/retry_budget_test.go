package hip4

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestDefaultRetryBudget(t *testing.T) {
	budget := DefaultRetryBudget()

	if budget.OperationTimeout != 15*time.Second {
		t.Fatalf(
			"unexpected operation timeout: %s",
			budget.OperationTimeout,
		)
	}

	if budget.MinAttemptBudget != 250*time.Millisecond {
		t.Fatalf(
			"unexpected minimum attempt budget: %s",
			budget.MinAttemptBudget,
		)
	}

	if err := budget.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRetryBudgetValidation(t *testing.T) {
	tests := []struct {
		name    string
		budget  RetryBudget
		wantErr bool
	}{
		{
			name:   "valid default",
			budget: DefaultRetryBudget(),
		},
		{
			name:    "zero value",
			budget:  RetryBudget{},
			wantErr: true,
		},
		{
			name: "negative operation timeout",
			budget: RetryBudget{
				OperationTimeout: -time.Second,
				MinAttemptBudget: time.Millisecond,
			},
			wantErr: true,
		},
		{
			name: "zero operation timeout",
			budget: RetryBudget{
				OperationTimeout: 0,
				MinAttemptBudget: time.Millisecond,
			},
			wantErr: true,
		},
		{
			name: "maximum operation timeout",
			budget: RetryBudget{
				OperationTimeout: MaxAllowedOperationTimeout,
				MinAttemptBudget: time.Millisecond,
			},
		},
		{
			name: "excessive operation timeout",
			budget: RetryBudget{
				OperationTimeout: MaxAllowedOperationTimeout +
					time.Nanosecond,
				MinAttemptBudget: time.Millisecond,
			},
			wantErr: true,
		},
		{
			name: "zero minimum attempt budget",
			budget: RetryBudget{
				OperationTimeout: time.Second,
				MinAttemptBudget: 0,
			},
			wantErr: true,
		},
		{
			name: "negative minimum attempt budget",
			budget: RetryBudget{
				OperationTimeout: time.Second,
				MinAttemptBudget: -time.Millisecond,
			},
			wantErr: true,
		},
		{
			name: "minimum exceeds operation timeout",
			budget: RetryBudget{
				OperationTimeout: time.Second,
				MinAttemptBudget: 2 * time.Second,
			},
			wantErr: true,
		},
		{
			name: "minimum equals operation timeout",
			budget: RetryBudget{
				OperationTimeout: time.Second,
				MinAttemptBudget: time.Second,
			},
		},
		{
			name: "smallest valid budget",
			budget: RetryBudget{
				OperationTimeout: time.Nanosecond,
				MinAttemptBudget: time.Nanosecond,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.budget.Validate()

			if (err != nil) != tt.wantErr {
				t.Fatalf(
					"error = %v, wantErr = %v",
					err,
					tt.wantErr,
				)
			}
		})
	}
}

func TestDefaultRetryBudgetIsolation(t *testing.T) {
	first := DefaultRetryBudget()

	first.OperationTimeout = time.Second
	first.MinAttemptBudget = time.Millisecond

	second := DefaultRetryBudget()

	if second.OperationTimeout != DefaultOperationTimeout {
		t.Fatal("default operation timeout was modified")
	}

	if second.MinAttemptBudget != DefaultMinAttemptBudget {
		t.Fatal("default minimum attempt budget was modified")
	}
}

func TestRemainingRetryBudget(t *testing.T) {
	now := time.Date(
		2026, time.December, 11,
		12, 0, 0, 0, time.UTC,
	)

	tests := []struct {
		name     string
		deadline time.Time
		want     time.Duration
	}{
		{
			name:     "future deadline",
			deadline: now.Add(5 * time.Second),
			want:     5 * time.Second,
		},
		{
			name:     "exact deadline",
			deadline: now,
			want:     0,
		},
		{
			name:     "expired deadline",
			deadline: now.Add(-time.Second),
			want:     0,
		},
		{
			name:     "zero deadline",
			deadline: time.Time{},
			want:     0,
		},
		{
			name:     "one nanosecond remaining",
			deadline: now.Add(time.Nanosecond),
			want:     time.Nanosecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := remainingRetryBudget(
				tt.deadline,
				now,
			)

			if got != tt.want {
				t.Fatalf(
					"remaining = %s, want %s",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestValidateRetryBudget(t *testing.T) {
	budget := DefaultRetryBudget()

	tests := []struct {
		name      string
		remaining time.Duration
		delay     time.Duration
		wantErr   error
	}{
		{
			name:      "sufficient budget",
			remaining: 5 * time.Second,
			delay:     time.Second,
		},
		{
			name:      "exact admission boundary",
			remaining: 1250 * time.Millisecond,
			delay:     time.Second,
		},
		{
			name: "one nanosecond below boundary",
			remaining: 1250*time.Millisecond -
				time.Nanosecond,
			delay:   time.Second,
			wantErr: ErrRetryBudgetExhausted,
		},
		{
			name:      "insufficient attempt reserve",
			remaining: 1200 * time.Millisecond,
			delay:     time.Second,
			wantErr:   ErrRetryBudgetExhausted,
		},
		{
			name:      "delay exceeds remaining budget",
			remaining: time.Second,
			delay:     2 * time.Second,
			wantErr:   ErrRetryBudgetExhausted,
		},
		{
			name:      "delay consumes entire budget",
			remaining: time.Second,
			delay:     time.Second,
			wantErr:   ErrRetryBudgetExhausted,
		},
		{
			name:      "zero remaining budget",
			remaining: 0,
			delay:     0,
			wantErr:   ErrRetryBudgetExhausted,
		},
		{
			name:      "negative remaining budget",
			remaining: -time.Second,
			delay:     0,
			wantErr:   ErrRetryBudgetExhausted,
		},
		{
			name:      "zero waiting period",
			remaining: time.Second,
			delay:     0,
		},
		{
			name:      "exact minimum with zero delay",
			remaining: budget.MinAttemptBudget,
			delay:     0,
		},
		{
			name: "below minimum with zero delay",
			remaining: budget.MinAttemptBudget -
				time.Nanosecond,
			delay:   0,
			wantErr: ErrRetryBudgetExhausted,
		},
		{
			name:      "remaining exceeds configured timeout",
			remaining: time.Hour,
			delay:     14 * time.Second,
		},
		{
			name:      "configured timeout remains authoritative",
			remaining: time.Hour,
			delay:     15 * time.Second,
			wantErr:   ErrRetryBudgetExhausted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRetryBudget(
				budget,
				tt.remaining,
				tt.delay,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"error = %v, want %v",
					err,
					tt.wantErr,
				)
			}
		})
	}
}

func TestValidateRetryBudgetInvalidConfig(t *testing.T) {
	err := validateRetryBudget(
		RetryBudget{},
		time.Second,
		time.Millisecond,
	)

	if err == nil {
		t.Fatal("invalid budget was accepted")
	}

	if errors.Is(err, ErrRetryBudgetExhausted) {
		t.Fatal(
			"configuration error misclassified as exhaustion",
		)
	}
}

func TestValidateRetryBudgetNegativeDelay(t *testing.T) {
	err := validateRetryBudget(
		DefaultRetryBudget(),
		time.Second,
		-time.Millisecond,
	)

	if err == nil {
		t.Fatal("negative retry delay was accepted")
	}

	if errors.Is(err, ErrRetryBudgetExhausted) {
		t.Fatal(
			"negative delay misclassified as exhaustion",
		)
	}
}

func TestValidateRetryBudgetOverflowProtection(t *testing.T) {
	budget := DefaultRetryBudget()

	maximum := time.Duration(math.MaxInt64)
	minimum := time.Duration(math.MinInt64)

	tests := []struct {
		name      string
		remaining time.Duration
		delay     time.Duration
	}{
		{
			name:      "maximum delay",
			remaining: time.Second,
			delay:     maximum,
		},
		{
			name:      "maximum remaining and delay",
			remaining: maximum,
			delay:     maximum,
		},
		{
			name:      "minimum remaining",
			remaining: minimum,
			delay:     0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRetryBudget(
				budget,
				tt.remaining,
				tt.delay,
			)

			if !errors.Is(err, ErrRetryBudgetExhausted) {
				t.Fatalf(
					"expected budget exhaustion, got %v",
					err,
				)
			}
		})
	}
}

func TestRetryBudgetSchedulingIntegration(t *testing.T) {
	policy := DefaultRetryPolicy()
	budget := DefaultRetryBudget()

	failure := &HTTPError{
		StatusCode: 429,
		Operation:  "outcomeMeta",
		RetryAfter: "1",
	}

	delay, err := calculateRetrySchedule(
		policy,
		1,
		failure,
		time.Now(),
		deterministicBackoff,
	)
	if err != nil {
		t.Fatal(err)
	}

	if delay != time.Second {
		t.Fatalf(
			"unexpected scheduled delay: %s",
			delay,
		)
	}

	err = validateRetryBudget(
		budget,
		1200*time.Millisecond,
		delay,
	)

	if !errors.Is(err, ErrRetryBudgetExhausted) {
		t.Fatal(
			"retry with insufficient execution time was admitted",
		)
	}

	err = validateRetryBudget(
		budget,
		1250*time.Millisecond,
		delay,
	)

	if err != nil {
		t.Fatalf(
			"retry at exact budget boundary rejected: %v",
			err,
		)
	}
}

func TestRetryBudgetInvariants(t *testing.T) {
	budget := DefaultRetryBudget()

	for remaining := time.Duration(0); remaining <= 5*time.Second; remaining += 50 * time.Millisecond {

		for delay := time.Duration(0); delay <= 5*time.Second; delay += 50 * time.Millisecond {

			err := validateRetryBudget(
				budget,
				remaining,
				delay,
			)

			wantAllowed :=
				remaining >= delay+budget.MinAttemptBudget

			if wantAllowed && err != nil {
				t.Fatalf(
					"valid retry rejected: remaining=%s delay=%s error=%v",
					remaining,
					delay,
					err,
				)
			}

			if !wantAllowed &&
				!errors.Is(err, ErrRetryBudgetExhausted) {
				t.Fatalf(
					"invalid retry admitted: remaining=%s delay=%s",
					remaining,
					delay,
				)
			}
		}
	}
}

func FuzzValidateRetryBudget(f *testing.F) {
	f.Add(
		int64(15*time.Second),
		int64(250*time.Millisecond),
		int64(5*time.Second),
		int64(time.Second),
	)

	f.Add(
		int64(15*time.Second),
		int64(250*time.Millisecond),
		int64(1200*time.Millisecond),
		int64(time.Second),
	)

	f.Add(
		int64(15*time.Second),
		int64(250*time.Millisecond),
		int64(math.MaxInt64),
		int64(math.MaxInt64),
	)

	f.Add(
		int64(0),
		int64(0),
		int64(0),
		int64(0),
	)

	f.Add(
		int64(15*time.Second),
		int64(250*time.Millisecond),
		int64(math.MinInt64),
		int64(math.MinInt64),
	)

	f.Fuzz(func(
		t *testing.T,
		timeout int64,
		minimum int64,
		remaining int64,
		delay int64,
	) {
		budget := RetryBudget{
			OperationTimeout: time.Duration(timeout),
			MinAttemptBudget: time.Duration(minimum),
		}

		err := validateRetryBudget(
			budget,
			time.Duration(remaining),
			time.Duration(delay),
		)

		if budget.Validate() != nil || delay < 0 {
			if err == nil {
				t.Fatal("invalid configuration accepted")
			}

			if errors.Is(err, ErrRetryBudgetExhausted) {
				t.Fatal(
					"invalid input misclassified as exhaustion",
				)
			}

			return
		}

		effectiveRemaining := remaining

		if effectiveRemaining > timeout {
			effectiveRemaining = timeout
		}

		// Independent admission calculation.
		// Subtract the minimum reserve first.
		wantAllowed := false

		if effectiveRemaining >= minimum {
			maximumWait := effectiveRemaining - minimum

			wantAllowed = delay <= maximumWait
		}

		if wantAllowed {
			if err != nil {
				t.Fatalf(
					"valid retry rejected: %v",
					err,
				)
			}

			return
		}

		if !errors.Is(err, ErrRetryBudgetExhausted) {
			t.Fatalf(
				"expected budget exhaustion, got %v",
				err,
			)
		}
	})
}
