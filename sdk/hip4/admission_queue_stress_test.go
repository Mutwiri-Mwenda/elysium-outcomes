package hip4

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func TestAdmissionQueueConcurrentCapacity(t *testing.T) {
	const capacity = 100
	const workers = 500

	queue := newTestAdmissionQueue(t, capacity)

	var accepted atomic.Int64
	var rejected atomic.Int64

	start := make(chan struct{})

	waiters := make(
		chan *admissionWaiter,
		workers,
	)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			waiter, err := queue.Enqueue(
				context.Background(),
			)

			if errors.Is(err, ErrAdmissionQueueFull) {
				rejected.Add(1)
				return
			}

			if err != nil {
				t.Error(err)
				return
			}

			accepted.Add(1)

			waiters <- waiter

			if queue.Len() > capacity {
				t.Error("queue exceeded capacity")
			}
		}()
	}

	close(start)

	wg.Wait()
	close(waiters)

	if accepted.Load() != capacity {
		t.Fatalf(
			"accepted=%d want=%d",
			accepted.Load(),
			capacity,
		)
	}

	if rejected.Load() != workers-capacity {
		t.Fatalf(
			"rejected=%d want=%d",
			rejected.Load(),
			workers-capacity,
		)
	}

	if queue.Len() != capacity {
		t.Fatal("incorrect queue length")
	}

	for waiter := range waiters {
		if !queue.Remove(waiter) {
			t.Fatal("waiter removal failed")
		}
	}

	if queue.Len() != 0 {
		t.Fatal("queue positions leaked")
	}
}

func TestAdmissionQueueConcurrentFIFO(t *testing.T) {
	synctest.Run(func() {
		const workers = 100

		queue := newTestAdmissionQueue(
			t,
			workers,
		)

		waiters := make(
			[]*admissionWaiter,
			workers,
		)

		// Establish a deterministic insertion order
		// before concurrent waiting begins.
		for i := range waiters {
			waiters[i] = enqueueTestWaiter(
				t,
				queue,
			)
		}

		order := make(chan int, workers)

		var wg sync.WaitGroup

		for i, waiter := range waiters {
			wg.Add(1)

			go func(
				index int,
				w *admissionWaiter,
			) {
				defer wg.Done()
				defer queue.Remove(w)

				err := w.WaitForHead(
					context.Background(),
				)

				if err != nil {
					t.Error(err)
					return
				}

				if !queue.IsHead(w) {
					t.Error("non-head waiter admitted")
					return
				}

				order <- index
			}(i, waiter)
		}

		wg.Wait()
		close(order)

		expected := 0

		for index := range order {
			if index != expected {
				t.Fatalf(
					"FIFO violation: got=%d want=%d",
					index,
					expected,
				)
			}

			expected++
		}

		if expected != workers {
			t.Fatal("not all waiters completed")
		}

		if queue.Len() != 0 {
			t.Fatal("queue positions leaked")
		}
	})
}

func TestAdmissionQueueConcurrentRemoval(t *testing.T) {
	const workers = 100

	queue := newTestAdmissionQueue(t, 2)

	first := enqueueTestWaiter(t, queue)
	second := enqueueTestWaiter(t, queue)

	var removed atomic.Int64

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if queue.Remove(first) {
				removed.Add(1)
			}
		}()
	}

	wg.Wait()

	if removed.Load() != 1 {
		t.Fatalf(
			"successful removals=%d want=1",
			removed.Load(),
		)
	}

	if queue.Len() != 1 ||
		!queue.IsHead(second) {
		t.Fatal("concurrent removal corrupted queue")
	}

	queue.Remove(second)
}

func TestAdmissionQueueConcurrentCancellation(
	t *testing.T,
) {
	synctest.Run(func() {
		const workers = 100

		queue := newTestAdmissionQueue(
			t,
			workers+1,
		)

		head := enqueueTestWaiter(t, queue)

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		var cancelled atomic.Int64

		var wg sync.WaitGroup

		for i := 0; i < workers; i++ {
			waiter := enqueueTestWaiter(
				t,
				queue,
			)

			wg.Add(1)

			go func(w *admissionWaiter) {
				defer wg.Done()
				defer queue.Remove(w)

				err := w.WaitForHead(ctx)

				if !errors.Is(err, context.Canceled) {
					t.Errorf(
						"unexpected error: %v",
						err,
					)
					return
				}

				cancelled.Add(1)
			}(waiter)
		}

		synctest.Wait()

		cancel()

		wg.Wait()

		if cancelled.Load() != workers {
			t.Fatal("not all waiters cancelled")
		}

		if queue.Len() != 1 ||
			!queue.IsHead(head) {
			t.Fatal("cancellation corrupted queue")
		}

		queue.Remove(head)

		if queue.Len() != 0 {
			t.Fatal("cancelled waiters leaked capacity")
		}
	})
}

func TestAdmissionQueueCancellationPromotionRace(
	t *testing.T,
) {
	const iterations = 100

	for i := 0; i < iterations; i++ {
		queue := newTestAdmissionQueue(t, 2)

		first := enqueueTestWaiter(t, queue)
		second := enqueueTestWaiter(t, queue)

		ctx, cancel := context.WithCancel(
			context.Background(),
		)

		start := make(chan struct{})

		var wg sync.WaitGroup

		wg.Add(3)

		go func() {
			defer wg.Done()
			defer queue.Remove(second)

			<-start

			err := second.WaitForHead(ctx)

			if err != nil &&
				!errors.Is(err, context.Canceled) {
				t.Errorf(
					"unexpected error: %v",
					err,
				)
			}
		}()

		go func() {
			defer wg.Done()

			<-start

			cancel()
		}()

		go func() {
			defer wg.Done()

			<-start

			queue.Remove(first)
		}()

		close(start)

		wg.Wait()

		cancel()

		if queue.Len() != 0 {
			t.Fatalf(
				"iteration %d leaked queue capacity",
				i,
			)
		}

		next := enqueueTestWaiter(t, queue)

		if !queue.IsHead(next) {
			t.Fatal("queue failed to recover")
		}

		queue.Remove(next)
	}
}

func TestAdmissionQueueConcurrentRemovalPromotionRace(
	t *testing.T,
) {
	const iterations = 100

	for i := 0; i < iterations; i++ {
		queue := newTestAdmissionQueue(t, 3)

		first := enqueueTestWaiter(t, queue)
		second := enqueueTestWaiter(t, queue)
		third := enqueueTestWaiter(t, queue)

		start := make(chan struct{})

		var wg sync.WaitGroup

		wg.Add(2)

		go func() {
			defer wg.Done()

			<-start

			queue.Remove(first)
		}()

		go func() {
			defer wg.Done()

			<-start

			queue.Remove(second)
		}()

		close(start)

		wg.Wait()

		if queue.Len() != 1 {
			t.Fatal("incorrect queue length")
		}

		if !queue.IsHead(third) {
			t.Fatal("remaining waiter was not promoted")
		}

		if err := third.WaitForHead(
			context.Background(),
		); err != nil {
			t.Fatal(err)
		}

		queue.Remove(third)

		if queue.Len() != 0 {
			t.Fatal("queue positions leaked")
		}
	}
}
