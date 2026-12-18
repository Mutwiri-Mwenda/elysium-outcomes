package hip4

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestStreamRegistryDeduplication(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	registry, err := newStreamRegistry(admission)
	if err != nil {
		t.Fatal(err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: OutcomeEncoding(110741),
	}

	ctx := context.Background()

	first, err := registry.acquire(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer first()

	second, err := registry.acquire(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer second()

	if registry.referenceCount(key) != 2 {
		t.Fatal("expected two references")
	}

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("registry consumed a physical permit")
	}

	first()
	first()

	if registry.referenceCount(key) != 1 {
		t.Fatal("expected one remaining reference")
	}

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("registry unexpectedly owns a physical permit")
	}

	second()

	if registry.referenceCount(key) != 0 {
		t.Fatal("reference leaked")
	}

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("subscription permit leaked")
	}
}

func TestStreamRegistryNetworkIsolation(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	registry, err := newStreamRegistry(admission)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	keys := []streamSubscriptionKey{
		{Network: Mainnet, Encoding: 110741},
		{Network: Testnet, Encoding: 110741},
		{Network: Testnet, Encoding: 110740},
	}

	for _, key := range keys {
		release, err := registry.acquire(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}

	mainnet := registry.desired(Mainnet)
	testnet := registry.desired(Testnet)

	if len(mainnet) != 1 || mainnet[0] != 110741 {
		t.Fatalf("unexpected mainnet subscriptions: %v", mainnet)
	}

	if len(testnet) != 2 ||
		testnet[0] != 110740 ||
		testnet[1] != 110741 {
		t.Fatalf("unexpected testnet subscriptions: %v", testnet)
	}

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("network registry consumed physical permits")
	}

	// Mutating a returned snapshot must not change
	// the registry's internal state.
	testnet[0] = 9990

	if registry.desired(Testnet)[0] != 110740 {
		t.Fatal("desired snapshot shares internal storage")
	}
}

func TestStreamRegistryCapacity(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	registry, err := newStreamRegistry(admission)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	for i := 1; i <= defaultStreamMaxDesiredSubscriptions; i++ {
		key := streamSubscriptionKey{
			Network:  Testnet,
			Encoding: OutcomeEncoding(i * 10),
		}

		release, err := registry.acquire(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}

	_, err = registry.acquire(ctx, streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 999990,
	})

	if !errors.Is(err, ErrStreamDesiredCapacity) {
		t.Fatalf("expected capacity rejection, got %v", err)
	}

	// Existing subscriptions can still gain references
	// without consuming another desired subscription slot.
	release, err := registry.acquire(ctx, streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("desired capacity consumed physical permits")
	}
}

func TestStreamRegistryConcurrentReferences(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	registry, err := newStreamRegistry(admission)
	if err != nil {
		t.Fatal(err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	const workers = 100

	var wg sync.WaitGroup

	releases := make(chan func(), workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			release, err := registry.acquire(
				context.Background(), key,
			)
			if err != nil {
				t.Error(err)
				return
			}

			releases <- release
		}()
	}

	wg.Wait()
	close(releases)

	if registry.referenceCount(key) != workers {
		t.Fatal("unexpected reference count")
	}

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("concurrent acquisition consumed physical permits")
	}

	for release := range releases {
		wg.Add(1)

		go func(release func()) {
			defer wg.Done()
			release()
			release()
		}(release)
	}

	wg.Wait()

	if registry.referenceCount(key) != 0 {
		t.Fatal("concurrent release leaked references")
	}

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("concurrent release leaked permits")
	}
}

func TestStreamRegistryInvalidInput(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	registry, err := newStreamRegistry(admission)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	keys := []streamSubscriptionKey{
		{Network: "invalid", Encoding: 110741},
		{Network: Testnet, Encoding: 110742},
	}

	for _, key := range keys {
		_, err := registry.acquire(ctx, key)
		if err == nil {
			t.Fatalf("accepted invalid key: %+v", key)
		}
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	_, err = registry.acquire(cancelled, streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("invalid acquisition leaked permits")
	}
}

func TestStreamRegistryNotifications(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	registry, err := newStreamRegistry(admission)
	if err != nil {
		t.Fatal(err)
	}

	expectChange := func() {
		t.Helper()

		select {
		case <-registry.changed:
		default:
			t.Fatal("expected registry notification")
		}
	}

	expectNoChange := func() {
		t.Helper()

		select {
		case <-registry.changed:
			t.Fatal("unexpected registry notification")
		default:
		}
	}

	ctx := context.Background()

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	expectNoChange()

	first, err := registry.acquire(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer first()

	expectChange()

	second, err := registry.acquire(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer second()

	// Duplicate interest does not change desired state.
	expectNoChange()

	first()
	expectNoChange()

	second()
	expectChange()

	second()
	expectNoChange()

	// Multiple changes must coalesce into one notification.
	for _, encoding := range []OutcomeEncoding{
		110740,
		110741,
		110750,
	} {
		release, err := registry.acquire(
			ctx,
			streamSubscriptionKey{
				Network:  Testnet,
				Encoding: encoding,
			},
		)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}

	expectChange()
	expectNoChange()

	if len(registry.desired(Testnet)) != 3 {
		t.Fatal("coalescing lost desired subscriptions")
	}
}

func TestStreamRegistryReferenceCapacity(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	registry, err := newStreamRegistry(admission)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	releases := make(
		[]func(),
		0,
		defaultStreamMaxReferences,
	)

	for i := 0; i < defaultStreamMaxReferences; i++ {
		release, err := registry.acquire(ctx, key)
		if err != nil {
			t.Fatal(err)
		}

		releases = append(releases, release)
	}

	defer func() {
		for _, release := range releases {
			release()
		}
	}()

	_, err = registry.acquire(ctx, key)

	if !errors.Is(err, ErrStreamReferenceCapacity) {
		t.Fatalf("expected reference capacity error: %v", err)
	}

	if registry.referenceCount(key) != defaultStreamMaxReferences {
		t.Fatal("incorrect reference count")
	}

	releases[0]()

	release, err := registry.acquire(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("references consumed physical capacity")
	}
}

func TestStreamRegistryPhysicalCapacityIndependence(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	registry, err := newStreamRegistry(admission)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	// Exhaust physical subscription capacity.
	for i := 0; i < defaultStreamMaxSubscriptions; i++ {
		release, err := admission.acquireSubscription(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}

	_, err = admission.acquireSubscription(ctx)

	if !errors.Is(err, ErrStreamSubscriptionCapacity) {
		t.Fatalf("expected physical capacity error: %v", err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	// Consumer interest remains admissible.
	release, err := registry.acquire(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	if registry.referenceCount(key) != 1 {
		t.Fatal("desired subscription was not registered")
	}

	release()

	if admission.subscriptions.InFlight() != defaultStreamMaxSubscriptions {
		t.Fatal("registry released physical capacity it did not own")
	}
}
