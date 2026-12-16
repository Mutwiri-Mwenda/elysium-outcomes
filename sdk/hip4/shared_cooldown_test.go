package hip4

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

func newTestSharedCooldown(
	t *testing.T,
) *sharedCooldown {
	t.Helper()

	cooldown, err := newSharedCooldown(
		DefaultRateLimitConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return cooldown
}

func cooldownHTTPError(
	status int,
	retryAfter string,
) error {
	return &HTTPError{
		StatusCode: status,
		Operation:  OperationL2Book,
		RetryAfter: retryAfter,
	}
}

func cooldown429(
	retryAfter string,
) error {
	return cooldownHTTPError(
		http.StatusTooManyRequests,
		retryAfter,
	)
}

func requireCooldownSnapshot(
	t *testing.T,
	cooldown *sharedCooldown,
) cooldownSnapshot {
	t.Helper()

	snapshot, err := cooldown.Snapshot()

	if err != nil {
		t.Fatal(err)
	}

	return snapshot
}

func TestSharedCooldownConfiguration(t *testing.T) {
	config := DefaultRateLimitConfig()

	config.MinSharedCooldown = 0

	cooldown, err := newSharedCooldown(config)

	if cooldown != nil ||
		!errors.Is(err, ErrInvalidRateLimitConfig) {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestSharedCooldownConfigurationIsolation(
	t *testing.T,
) {
	config := DefaultRateLimitConfig()

	cooldown, err := newSharedCooldown(config)

	if err != nil {
		t.Fatal(err)
	}

	config.MinSharedCooldown = 10 * time.Second

	if cooldown.config.MinSharedCooldown !=
		DefaultMinSharedCooldown {
		t.Fatal("configuration was not isolated")
	}
}

func TestSharedCooldownInitiallyInactive(
	t *testing.T,
) {
	cooldown := newTestSharedCooldown(t)

	snapshot := requireCooldownSnapshot(
		t,
		cooldown,
	)

	if snapshot.Blocked ||
		snapshot.Remaining(time.Now()) != 0 {
		t.Fatal("new cooldown is active")
	}

	select {
	case <-snapshot.Changed:
		t.Fatal("unexpected state notification")
	default:
	}
}

func TestSharedCooldownUninitialized(t *testing.T) {
	var nilCooldown *sharedCooldown
	var zeroCooldown sharedCooldown

	for _, cooldown := range []*sharedCooldown{
		nilCooldown,
		&zeroCooldown,
	} {
		_, err := cooldown.Snapshot()

		if !errors.Is(err, ErrAdmissionUnavailable) {
			t.Fatalf("unexpected snapshot error: %v", err)
		}

		err = cooldown.Observe(cooldown429("5"))

		if !errors.Is(err, ErrAdmissionUnavailable) {
			t.Fatalf("unexpected observe error: %v", err)
		}

		err = cooldown.Wait(context.Background())

		if !errors.Is(err, ErrAdmissionUnavailable) {
			t.Fatalf("unexpected wait error: %v", err)
		}
	}
}

func TestSharedCooldownIgnoresNon429(t *testing.T) {
	cooldown := newTestSharedCooldown(t)

	failures := []error{
		nil,
		errors.New("network failure"),
		cooldownHTTPError(200, "10"),
		cooldownHTTPError(400, "10"),
		cooldownHTTPError(500, "10"),
		cooldownHTTPError(503, "10"),
		context.Canceled,
		context.DeadlineExceeded,
	}

	for _, failure := range failures {
		if err := cooldown.Observe(failure); err != nil {
			t.Fatal(err)
		}
	}

	snapshot := requireCooldownSnapshot(
		t,
		cooldown,
	)

	if snapshot.Blocked ||
		snapshot.Remaining(time.Now()) != 0 {
		t.Fatal("non-429 failure activated cooldown")
	}
}

func TestSharedCooldownRetryAfterSeconds(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		snapshot := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if got := snapshot.Remaining(time.Now()); got !=
			5*time.Second {
			t.Fatalf("remaining=%s", got)
		}
	})
}

func TestSharedCooldownRetryAfterHTTPDate(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		header := time.Now().
			Add(10 * time.Second).
			UTC().
			Format(http.TimeFormat)

		if err := cooldown.Observe(
			cooldown429(header),
		); err != nil {
			t.Fatal(err)
		}

		snapshot := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if got := snapshot.Remaining(time.Now()); got !=
			10*time.Second {
			t.Fatalf("remaining=%s", got)
		}
	})
}

func TestSharedCooldownFallbacks(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   time.Duration
	}{
		{
			"missing",
			"",
			DefaultMinSharedCooldown,
		},
		{
			"whitespace",
			" \t ",
			DefaultMinSharedCooldown,
		},
		{
			"zero",
			"0",
			DefaultMinSharedCooldown,
		},
		{
			"malformed",
			"invalid",
			DefaultMaxSharedCooldown,
		},
		{
			"negative",
			"-10",
			DefaultMaxSharedCooldown,
		},
		{
			"fractional",
			"1.5",
			DefaultMaxSharedCooldown,
		},
		{
			"valid above fallback maximum",
			"120",
			120 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cooldown := newTestSharedCooldown(t)

				err := cooldown.Observe(
					cooldown429(tt.header),
				)

				if err != nil {
					t.Fatal(err)
				}

				snapshot := requireCooldownSnapshot(
					t,
					cooldown,
				)

				got := snapshot.Remaining(time.Now())

				if got != tt.want {
					t.Fatalf(
						"remaining=%s want=%s",
						got,
						tt.want,
					)
				}
			})
		})
	}
}

func TestSharedCooldownPastHTTPDate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		header := time.Now().
			Add(-time.Hour).
			UTC().
			Format(http.TimeFormat)

		if err := cooldown.Observe(
			cooldown429(header),
		); err != nil {
			t.Fatal(err)
		}

		snapshot := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if snapshot.Remaining(time.Now()) !=
			DefaultMinSharedCooldown {
			t.Fatal("past date did not apply minimum")
		}
	})
}

func TestSharedCooldownWrappedHTTPError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		failure := fmt.Errorf(
			"upstream failure: %w",
			cooldown429("7"),
		)

		if err := cooldown.Observe(failure); err != nil {
			t.Fatal(err)
		}

		snapshot := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if snapshot.Remaining(time.Now()) !=
			7*time.Second {
			t.Fatal("wrapped HTTP error was ignored")
		}
	})
}

func TestSharedCooldownNeverShortens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("20"),
		); err != nil {
			t.Fatal(err)
		}

		first := requireCooldownSnapshot(
			t,
			cooldown,
		)

		time.Sleep(2 * time.Second)

		if err := cooldown.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		second := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if !second.Until.Equal(first.Until) {
			t.Fatal("shorter update changed deadline")
		}

		if second.Remaining(time.Now()) !=
			18*time.Second {
			t.Fatal("incorrect remaining cooldown")
		}

		if first.Changed != second.Changed {
			t.Fatal("unchanged state sent notification")
		}
	})
}

func TestSharedCooldownExtension(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		first := requireCooldownSnapshot(
			t,
			cooldown,
		)

		time.Sleep(2 * time.Second)

		if err := cooldown.Observe(
			cooldown429("10"),
		); err != nil {
			t.Fatal(err)
		}

		second := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if second.Until.Sub(first.Until) !=
			7*time.Second {
			t.Fatal("incorrect cooldown extension")
		}

		select {
		case <-first.Changed:
		default:
			t.Fatal("old snapshot was not notified")
		}

		select {
		case <-second.Changed:
			t.Fatal("new notification already closed")
		default:
		}
	})
}

func TestSharedCooldownNon429CannotClear(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		cooldown := newTestSharedCooldown(t)

		if err := cooldown.Observe(
			cooldown429("10"),
		); err != nil {
			t.Fatal(err)
		}

		before := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if err := cooldown.Observe(
			cooldownHTTPError(200, ""),
		); err != nil {
			t.Fatal(err)
		}

		after := requireCooldownSnapshot(
			t,
			cooldown,
		)

		if !after.Until.Equal(before.Until) {
			t.Fatal("non-429 response cleared cooldown")
		}
	})
}

func TestSharedCooldownUnrepresentableDuration(
	t *testing.T,
) {
	cooldown := newTestSharedCooldown(t)

	before := requireCooldownSnapshot(
		t,
		cooldown,
	)

	err := cooldown.Observe(
		cooldown429("999999999999999999999999999"),
	)

	if !errors.Is(err, ErrCooldownBlocked) {
		t.Fatalf("unexpected error: %v", err)
	}

	after := requireCooldownSnapshot(
		t,
		cooldown,
	)

	if !after.Blocked {
		t.Fatal("unrepresentable duration did not block")
	}

	select {
	case <-before.Changed:
	default:
		t.Fatal("blocked transition was not notified")
	}

	err = cooldown.Wait(context.Background())

	if !errors.Is(err, ErrCooldownBlocked) {
		t.Fatalf("unexpected wait error: %v", err)
	}
}

func TestSharedCooldownBlockedStatePersists(
	t *testing.T,
) {
	cooldown := newTestSharedCooldown(t)

	err := cooldown.Observe(
		cooldown429("999999999999999999999999999"),
	)

	if !errors.Is(err, ErrCooldownBlocked) {
		t.Fatal(err)
	}

	err = cooldown.Observe(cooldown429("1"))

	if !errors.Is(err, ErrCooldownBlocked) {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := cooldown.Observe(nil); err != nil {
		t.Fatal(err)
	}

	snapshot := requireCooldownSnapshot(
		t,
		cooldown,
	)

	if !snapshot.Blocked {
		t.Fatal("blocked state was cleared")
	}
}
