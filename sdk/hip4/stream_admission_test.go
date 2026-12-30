package hip4

import (
	"context"
	"errors"
	"sync"
	"testing"

	"golang.org/x/time/rate"
)

func TestStreamAdmissionConnectionCapacity(t *testing.T) {
	a, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	// Isolate concurrency from connection rate limiting.
	a.connectionRate = rate.NewLimiter(rate.Inf, 2)

	ctx := context.Background()

	first, err := a.acquireConnection(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first()

	second, err := a.acquireConnection(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second()

	_, err = a.acquireConnection(ctx)
	if !errors.Is(err, ErrStreamConnectionCapacity) {
		t.Fatalf("expected capacity error, got %v", err)
	}

	first()
	first()

	third, err := a.acquireConnection(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer third()

	if got := a.connections.InFlight(); got != 2 {
		t.Fatalf("expected 2 permits, got %d", got)
	}
}

func TestStreamAdmissionConnectionRate(t *testing.T) {
	a, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	// Disable refill for deterministic testing.
	a.connectionRate = rate.NewLimiter(0, 2)

	ctx := context.Background()

	for i := 0; i < 2; i++ {
		release, err := a.acquireConnection(ctx)
		if err != nil {
			t.Fatal(err)
		}

		release()
	}

	_, err = a.acquireConnection(ctx)
	if !errors.Is(err, ErrStreamConnectionRate) {
		t.Fatalf("expected rate error, got %v", err)
	}

	if got := a.connections.InFlight(); got != 0 {
		t.Fatalf("connection permit leaked: %d", got)
	}
}

func TestStreamAdmissionSubscriptionCapacity(t *testing.T) {
	a, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	var releases []func()

	for i := 0; i < defaultStreamMaxSubscriptions; i++ {
		release, err := a.acquireSubscription(ctx)
		if err != nil {
			t.Fatal(err)
		}

		releases = append(releases, release)
		defer release()
	}

	_, err = a.acquireSubscription(ctx)
	if !errors.Is(err, ErrStreamSubscriptionCapacity) {
		t.Fatalf("expected capacity error, got %v", err)
	}

	releases[0]()
	releases[0]()

	release, err := a.acquireSubscription(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	if got := a.subscriptions.InFlight(); got !=
		defaultStreamMaxSubscriptions {
		t.Fatalf("unexpected subscription count: %d", got)
	}
}

func TestStreamAdmissionMessageRate(t *testing.T) {
	a, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	a.messageRate = rate.NewLimiter(0, 3)

	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if err := a.admitMessage(ctx); err != nil {
			t.Fatal(err)
		}
	}

	err = a.admitMessage(ctx)

	if !errors.Is(err, ErrStreamMessageRate) {
		t.Fatalf("expected message rate error, got %v", err)
	}
}

func TestStreamAdmissionCancellation(t *testing.T) {
	a, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	_, err = a.acquireConnection(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	_, err = a.acquireSubscription(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	err = a.admitMessage(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	if a.connections.InFlight() != 0 ||
		a.subscriptions.InFlight() != 0 {
		t.Fatal("cancelled admission leaked permits")
	}
}

func TestStreamAdmissionSharedScope(t *testing.T) {
	const workers = 100

	results := make(chan *streamAdmission, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			a, err := getDefaultStreamAdmission()
			if err != nil {
				t.Error(err)
				return
			}

			results <- a
		}()
	}

	wg.Wait()
	close(results)

	var first *streamAdmission
	count := 0

	for a := range results {
		count++

		if first == nil {
			first = a
		}

		if a != first {
			t.Fatal("multiple default admission scopes")
		}
	}

	if count != workers {
		t.Fatalf("expected %d results, got %d", workers, count)
	}
}
