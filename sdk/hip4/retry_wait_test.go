package hip4

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestNewOperationContextDefaultDeadline(t *testing.T) {
	budget := DefaultRetryBudget()
	before := time.Now()

	ctx, cancel, err := newOperationContext(
		context.Background(),
		budget,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()

	after := time.Now()

	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("operation context has no deadline")
	}

	if deadline.Before(before.Add(budget.OperationTimeout)) {
		t.Fatal("operation deadline is too early")
	}

	if deadline.After(after.Add(budget.OperationTimeout)) {
		t.Fatal("operation deadline exceeds configured timeout")
	}
}

func TestNewOperationContextParentDeadlineWins(t *testing.T) {
	parent, cancelParent := context.WithTimeout(
		context.Background(),
		2*time.Second,
	)
	defer cancelParent()

	ctx, cancel, err := newOperationContext(
		parent,
		DefaultRetryBudget(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()

	parentDeadline, _ := parent.Deadline()
	deadline, ok := ctx.Deadline()

	if !ok {
		t.Fatal("missing operation deadline")
	}

	if !deadline.Equal(parentDeadline) {
		t.Fatalf(
			"deadline = %v, want %v",
			deadline,
			parentDeadline,
		)
	}
}

func TestNewOperationContextSDKDeadlineWins(t *testing.T) {
	parent, cancelParent := context.WithTimeout(
		context.Background(),
		time.Minute,
	)
	defer cancelParent()

	budget := DefaultRetryBudget()
	before := time.Now()

	ctx, cancel, err := newOperationContext(
		parent,
		budget,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()

	after := time.Now()

	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("missing operation deadline")
	}

	parentDeadline, _ := parent.Deadline()

	if !deadline.Before(parentDeadline) {
		t.Fatal("SDK deadline did not take precedence")
	}

	if deadline.Before(before.Add(budget.OperationTimeout)) ||
		deadline.After(after.Add(budget.OperationTimeout)) {
		t.Fatal("incorrect SDK operation deadline")
	}
}

func TestNewOperationContextNilParent(t *testing.T) {
	ctx, cancel, err := newOperationContext(
		nil,
		DefaultRetryBudget(),
	)

	if err == nil || ctx != nil || cancel != nil {
		t.Fatal("nil parent context was accepted")
	}
}

func TestNewOperationContextInvalidBudget(t *testing.T) {
	ctx, cancel, err := newOperationContext(
		context.Background(),
		RetryBudget{},
	)

	if err == nil || ctx != nil || cancel != nil {
		t.Fatal("invalid retry budget was accepted")
	}
}

func TestNewOperationContextCancelledParent(t *testing.T) {
	parent, cancelParent := context.WithCancel(
		context.Background(),
	)
	cancelParent()

	ctx, cancel, err := newOperationContext(
		parent,
		DefaultRetryBudget(),
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}

	if ctx != nil || cancel != nil {
		t.Fatal("cancelled parent produced an operation context")
	}
}

func TestNewOperationContextExpiredParent(t *testing.T) {
	parent, cancelParent := context.WithDeadline(
		context.Background(),
		time.Now().Add(-time.Second),
	)
	defer cancelParent()

	ctx, cancel, err := newOperationContext(
		parent,
		DefaultRetryBudget(),
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}

	if ctx != nil || cancel != nil {
		t.Fatal("expired parent produced an operation context")
	}
}

func TestNewOperationContextCancellationPropagation(t *testing.T) {
	parent, cancelParent := context.WithCancel(
		context.Background(),
	)
	defer cancelParent()

	ctx, cancel, err := newOperationContext(
		parent,
		DefaultRetryBudget(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()

	cancelParent()

	<-ctx.Done()

	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("unexpected context error: %v", ctx.Err())
	}
}

func TestNewOperationContextCancellationIsolation(t *testing.T) {
	parent, cancelParent := context.WithCancel(
		context.Background(),
	)
	defer cancelParent()

	first, cancelFirst, err := newOperationContext(
		parent,
		DefaultRetryBudget(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cancelFirst()

	second, cancelSecond, err := newOperationContext(
		parent,
		DefaultRetryBudget(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cancelSecond()

	cancelFirst()

	if !errors.Is(first.Err(), context.Canceled) {
		t.Fatal("first operation was not cancelled")
	}

	if second.Err() != nil {
		t.Fatal("cancellation affected another operation")
	}

	if parent.Err() != nil {
		t.Fatal("child cancellation affected parent")
	}
}

func TestNewOperationContextTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		budget := RetryBudget{
			OperationTimeout: 50 * time.Millisecond,
			MinAttemptBudget: 10 * time.Millisecond,
		}

		ctx, cancel, err := newOperationContext(
			context.Background(),
			budget,
		)
		if err != nil {
			t.Fatal(err)
		}
		defer cancel()

		start := time.Now()

		<-ctx.Done()

		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			t.Fatalf("unexpected error: %v", ctx.Err())
		}

		if elapsed := time.Since(start); elapsed != budget.OperationTimeout {
			t.Fatalf("unexpected timeout duration: %s", elapsed)
		}
	})
}

func TestWaitForRetryNilContext(t *testing.T) {
	if err := waitForRetry(nil, time.Second); err == nil {
		t.Fatal("nil context was accepted")
	}
}

func TestWaitForRetryNegativeDelay(t *testing.T) {
	err := waitForRetry(
		context.Background(),
		-time.Millisecond,
	)

	if err == nil {
		t.Fatal("negative delay was accepted")
	}
}

func TestWaitForRetryZeroDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		if err := waitForRetry(context.Background(), 0); err != nil {
			t.Fatal(err)
		}

		if elapsed := time.Since(start); elapsed != 0 {
			t.Fatalf("zero delay consumed time: %s", elapsed)
		}
	})
}

func TestWaitForRetryAlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	for _, delay := range []time.Duration{
		0,
		time.Second,
		time.Hour,
	} {
		err := waitForRetry(ctx, delay)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf(
				"delay=%s: expected cancellation, got %v",
				delay,
				err,
			)
		}
	}
}

func TestWaitForRetryAlreadyExpired(t *testing.T) {
	ctx, cancel := context.WithDeadline(
		context.Background(),
		time.Now().Add(-time.Second),
	)
	defer cancel()

	err := waitForRetry(ctx, time.Second)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
}

func TestWaitForRetryCompletes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		delay := 200 * time.Millisecond
		start := time.Now()

		err := waitForRetry(
			context.Background(),
			delay,
		)
		if err != nil {
			t.Fatal(err)
		}

		if elapsed := time.Since(start); elapsed != delay {
			t.Fatalf(
				"elapsed = %s, want %s",
				elapsed,
				delay,
			)
		}
	})
}

func TestWaitForRetryInFlightCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		result := make(chan error, 1)

		go func() {
			result <- waitForRetry(ctx, time.Hour)
		}()

		// Ensure the waiting goroutine is blocked
		// before cancellation is triggered.
		synctest.Wait()

		start := time.Now()

		cancel()

		err := <-result

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}

		if elapsed := time.Since(start); elapsed != 0 {
			t.Fatalf("cancellation consumed virtual time: %s", elapsed)
		}
	})
}

func TestWaitForRetryDeadlineInterruptsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			100*time.Millisecond,
		)
		defer cancel()

		start := time.Now()

		err := waitForRetry(ctx, 5*time.Second)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected deadline exceeded, got %v", err)
		}

		if elapsed := time.Since(start); elapsed != 100*time.Millisecond {
			t.Fatalf("unexpected waiting duration: %s", elapsed)
		}
	})
}

func TestWaitForRetryConcurrentCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		const workers = 100

		results := make(chan error, workers)

		var wg sync.WaitGroup

		for i := 0; i < workers; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				results <- waitForRetry(ctx, time.Hour)
			}()
		}

		synctest.Wait()

		cancel()

		wg.Wait()
		close(results)

		count := 0

		for err := range results {
			if !errors.Is(err, context.Canceled) {
				t.Errorf("unexpected waiting error: %v", err)
			}

			count++
		}

		if count != workers {
			t.Fatalf("received %d results, want %d", count, workers)
		}
	})
}

func TestWaitForRetryOperationBudgetIntegration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parent, cancelParent := context.WithTimeout(
			context.Background(),
			2*time.Second,
		)
		defer cancelParent()

		ctx, cancel, err := newOperationContext(
			parent,
			DefaultRetryBudget(),
		)
		if err != nil {
			t.Fatal(err)
		}
		defer cancel()

		start := time.Now()

		err = waitForRetry(ctx, 5*time.Second)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected parent deadline, got %v", err)
		}

		if elapsed := time.Since(start); elapsed != 2*time.Second {
			t.Fatalf("parent deadline was not respected: %s", elapsed)
		}
	})
}
