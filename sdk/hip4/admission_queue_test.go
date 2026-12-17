package hip4

import (
	"context"
	"errors"
	"math"
	"testing"
	"testing/synctest"
	"time"
)

func newTestAdmissionQueue(
	t *testing.T,
	capacity int,
) *admissionQueue {
	t.Helper()

	queue, err := newAdmissionQueue(capacity)

	if err != nil {
		t.Fatal(err)
	}

	return queue
}

func enqueueTestWaiter(
	t *testing.T,
	queue *admissionQueue,
) *admissionWaiter {
	t.Helper()

	waiter, err := queue.Enqueue(
		context.Background(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return waiter
}

func TestAdmissionQueueConfiguration(t *testing.T) {
	tests := []struct {
		capacity int
		valid    bool
	}{
		{-1, false},
		{0, true},
		{1, true},
		{100, true},
		{MaxAllowedQueuedAttempts, true},
		{MaxAllowedQueuedAttempts + 1, false},
		{math.MaxInt, false},
		{math.MinInt, false},
	}

	for _, tt := range tests {
		queue, err := newAdmissionQueue(tt.capacity)

		if !tt.valid {
			if queue != nil ||
				!errors.Is(err, ErrInvalidQueueCapacity) {
				t.Fatalf(
					"capacity=%d unexpected result: %v",
					tt.capacity,
					err,
				)
			}

			continue
		}

		if err != nil {
			t.Fatal(err)
		}

		if queue.Capacity() != tt.capacity {
			t.Fatal("incorrect queue capacity")
		}

		if queue.Len() != 0 {
			t.Fatal("new queue is not empty")
		}
	}
}

func TestAdmissionQueueZeroCapacity(t *testing.T) {
	queue := newTestAdmissionQueue(t, 0)

	waiter, err := queue.Enqueue(
		context.Background(),
	)

	if waiter != nil ||
		!errors.Is(err, ErrAdmissionQueueFull) {
		t.Fatalf("unexpected result: %v", err)
	}

	if queue.Len() != 0 {
		t.Fatal("zero-capacity queue retained a waiter")
	}
}

func TestAdmissionQueueFull(t *testing.T) {
	queue := newTestAdmissionQueue(t, 2)

	first := enqueueTestWaiter(t, queue)
	second := enqueueTestWaiter(t, queue)

	defer queue.Remove(first)
	defer queue.Remove(second)

	third, err := queue.Enqueue(
		context.Background(),
	)

	if third != nil ||
		!errors.Is(err, ErrAdmissionQueueFull) {
		t.Fatalf("unexpected result: %v", err)
	}

	if queue.Len() != 2 {
		t.Fatal("queue exceeded capacity")
	}
}

func TestAdmissionQueueFIFO(t *testing.T) {
	queue := newTestAdmissionQueue(t, 3)

	first := enqueueTestWaiter(t, queue)
	second := enqueueTestWaiter(t, queue)
	third := enqueueTestWaiter(t, queue)

	waiters := []*admissionWaiter{
		first,
		second,
		third,
	}

	for i, waiter := range waiters {
		if !queue.IsHead(waiter) {
			t.Fatalf("waiter %d is not head", i)
		}

		if err := waiter.WaitForHead(
			context.Background(),
		); err != nil {
			t.Fatal(err)
		}

		if !queue.Remove(waiter) {
			t.Fatal("head removal failed")
		}
	}

	if queue.Len() != 0 {
		t.Fatal("queue positions leaked")
	}
}

func TestAdmissionQueueHeadNotificationPersistent(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		queue := newTestAdmissionQueue(t, 2)

		first := enqueueTestWaiter(t, queue)
		second := enqueueTestWaiter(t, queue)

		queue.Remove(first)

		// The second waiter becomes eligible before
		// it begins waiting.
		time.Sleep(time.Second)

		start := time.Now()

		err := second.WaitForHead(
			context.Background(),
		)

		if err != nil {
			t.Fatal(err)
		}

		if time.Since(start) != 0 {
			t.Fatal("head notification was lost")
		}

		queue.Remove(second)
	})
}

func TestAdmissionQueueMiddleRemoval(t *testing.T) {
	queue := newTestAdmissionQueue(t, 3)

	first := enqueueTestWaiter(t, queue)
	second := enqueueTestWaiter(t, queue)
	third := enqueueTestWaiter(t, queue)

	if !queue.Remove(second) {
		t.Fatal("middle removal failed")
	}

	if queue.Len() != 2 {
		t.Fatal("incorrect queue length")
	}

	if !queue.IsHead(first) {
		t.Fatal("middle removal changed the head")
	}

	if queue.IsHead(third) {
		t.Fatal("third waiter promoted prematurely")
	}

	select {
	case <-third.ready:
		t.Fatal("third waiter notified prematurely")
	default:
	}

	queue.Remove(first)

	if !queue.IsHead(third) {
		t.Fatal("third waiter was not promoted")
	}

	queue.Remove(third)

	if queue.Len() != 0 {
		t.Fatal("queue positions leaked")
	}
}

func TestAdmissionQueueRemovalRestoresCapacity(
	t *testing.T,
) {
	queue := newTestAdmissionQueue(t, 1)

	first := enqueueTestWaiter(t, queue)

	if !queue.Remove(first) {
		t.Fatal("removal failed")
	}

	second := enqueueTestWaiter(t, queue)

	if !queue.IsHead(second) {
		t.Fatal("released capacity was not restored")
	}

	queue.Remove(second)
}

func TestAdmissionQueueIdempotentRemoval(t *testing.T) {
	queue := newTestAdmissionQueue(t, 2)

	first := enqueueTestWaiter(t, queue)
	second := enqueueTestWaiter(t, queue)

	if !queue.Remove(first) {
		t.Fatal("initial removal failed")
	}

	for range 100 {
		if queue.Remove(first) {
			t.Fatal("duplicate removal succeeded")
		}
	}

	if queue.Len() != 1 ||
		!queue.IsHead(second) {
		t.Fatal("duplicate removal corrupted queue")
	}

	queue.Remove(second)
}

func TestAdmissionQueueForeignWaiter(t *testing.T) {
	firstQueue := newTestAdmissionQueue(t, 1)
	secondQueue := newTestAdmissionQueue(t, 1)

	waiter := enqueueTestWaiter(t, firstQueue)

	if secondQueue.Remove(waiter) {
		t.Fatal("foreign waiter was removed")
	}

	if secondQueue.IsHead(waiter) {
		t.Fatal("foreign waiter reported as head")
	}

	if firstQueue.Len() != 1 {
		t.Fatal("owning queue was corrupted")
	}

	firstQueue.Remove(waiter)
}

func TestAdmissionQueueNilWaiter(t *testing.T) {
	queue := newTestAdmissionQueue(t, 1)

	if queue.Remove(nil) {
		t.Fatal("nil waiter was removed")
	}

	if queue.IsHead(nil) {
		t.Fatal("nil waiter reported as head")
	}

	var waiter *admissionWaiter

	err := waiter.WaitForHead(
		context.Background(),
	)

	if !errors.Is(err, ErrAdmissionUnavailable) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAdmissionQueueUninitialized(t *testing.T) {
	var nilQueue *admissionQueue
	var zeroQueue admissionQueue

	for _, queue := range []*admissionQueue{
		nilQueue,
		&zeroQueue,
	} {
		if queue.Len() != 0 ||
			queue.Capacity() != 0 {
			t.Fatal("unexpected uninitialized state")
		}

		waiter, err := queue.Enqueue(
			context.Background(),
		)

		if waiter != nil ||
			!errors.Is(err, ErrAdmissionUnavailable) {
			t.Fatalf("unexpected result: %v", err)
		}

		if queue.Remove(nil) ||
			queue.IsHead(nil) {
			t.Fatal("invalid queue operation succeeded")
		}
	}
}

func TestAdmissionQueueNilContext(t *testing.T) {
	queue := newTestAdmissionQueue(t, 1)

	var nilContext context.Context
	waiter, err := queue.Enqueue(nilContext)

	if waiter != nil || err == nil {
		t.Fatal("nil context accepted")
	}

	if queue.Len() != 0 {
		t.Fatal("invalid request consumed capacity")
	}

	waiter = enqueueTestWaiter(t, queue)
	defer queue.Remove(waiter)

	if err := waiter.WaitForHead(nilContext); err == nil {
		t.Fatal("nil waiter context accepted")
	}
}

func TestAdmissionQueueCancelledEnqueue(t *testing.T) {
	queue := newTestAdmissionQueue(t, 1)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	waiter, err := queue.Enqueue(ctx)

	if waiter != nil ||
		!errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected result: %v", err)
	}

	if queue.Len() != 0 {
		t.Fatal("cancelled request consumed capacity")
	}
}

func TestAdmissionQueueCancelledHead(t *testing.T) {
	queue := newTestAdmissionQueue(t, 2)

	first := enqueueTestWaiter(t, queue)
	second := enqueueTestWaiter(t, queue)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	err := first.WaitForHead(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if queue.Len() != 1 ||
		!queue.IsHead(second) {
		t.Fatal("cancelled head was not removed")
	}

	queue.Remove(second)
}

func TestAdmissionQueueBlockingWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := newTestAdmissionQueue(t, 2)

		first := enqueueTestWaiter(t, queue)
		second := enqueueTestWaiter(t, queue)

		results := make(chan error, 1)

		go func() {
			results <- second.WaitForHead(
				context.Background(),
			)
		}()

		synctest.Wait()

		select {
		case <-results:
			t.Fatal("non-head waiter became eligible")
		default:
		}

		queue.Remove(first)

		if err := <-results; err != nil {
			t.Fatal(err)
		}

		if queue.Len() != 1 {
			t.Fatal("head eligibility removed waiter")
		}

		queue.Remove(second)
	})
}

func TestAdmissionQueueCancellationWhileWaiting(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		queue := newTestAdmissionQueue(t, 3)

		first := enqueueTestWaiter(t, queue)
		second := enqueueTestWaiter(t, queue)
		third := enqueueTestWaiter(t, queue)

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		results := make(chan error, 1)

		go func() {
			results <- second.WaitForHead(ctx)
		}()

		synctest.Wait()

		cancel()

		if err := <-results; !errors.Is(
			err,
			context.Canceled,
		) {
			t.Fatalf("unexpected error: %v", err)
		}

		if queue.Len() != 2 {
			t.Fatal("cancelled waiter leaked capacity")
		}

		if !queue.IsHead(first) {
			t.Fatal("cancellation changed active head")
		}

		queue.Remove(first)

		if !queue.IsHead(third) {
			t.Fatal("remaining waiter was not promoted")
		}

		queue.Remove(third)
	})
}

func TestAdmissionQueueDeadlineWhileWaiting(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		queue := newTestAdmissionQueue(t, 2)

		first := enqueueTestWaiter(t, queue)
		second := enqueueTestWaiter(t, queue)

		ctx, cancel := context.WithTimeout(
			context.Background(),
			250*time.Millisecond,
		)
		defer cancel()

		start := time.Now()

		err := second.WaitForHead(ctx)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected error: %v", err)
		}

		if elapsed := time.Since(start); elapsed !=
			250*time.Millisecond {
			t.Fatalf("unexpected wait: %s", elapsed)
		}

		if queue.Len() != 1 ||
			!queue.IsHead(first) {
			t.Fatal("deadline corrupted queue")
		}

		queue.Remove(first)
	})
}

func TestAdmissionQueueExternalRemoval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := newTestAdmissionQueue(t, 2)

		first := enqueueTestWaiter(t, queue)
		second := enqueueTestWaiter(t, queue)

		results := make(chan error, 1)

		go func() {
			results <- second.WaitForHead(
				context.Background(),
			)
		}()

		synctest.Wait()

		queue.Remove(second)

		if err := <-results; !errors.Is(
			err,
			ErrWaiterRemoved,
		) {
			t.Fatalf("unexpected error: %v", err)
		}

		queue.Remove(first)

		if queue.Len() != 0 {
			t.Fatal("queue positions leaked")
		}
	})
}

func TestAdmissionQueueRemovedHeadCannotReenter(
	t *testing.T,
) {
	queue := newTestAdmissionQueue(t, 1)

	waiter := enqueueTestWaiter(t, queue)

	queue.Remove(waiter)

	err := waiter.WaitForHead(
		context.Background(),
	)

	if !errors.Is(err, ErrWaiterRemoved) {
		t.Fatalf("unexpected error: %v", err)
	}

	if queue.IsHead(waiter) {
		t.Fatal("removed waiter reported as head")
	}
}
