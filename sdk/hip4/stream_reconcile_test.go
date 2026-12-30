package hip4

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStreamReconcileLifecycle(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	state, err := newStreamSubscriptionState(admission)
	if err != nil {
		t.Fatal(err)
	}
	defer state.releaseAfterConnectionClosed()

	ctx := context.Background()
	deadline := time.Now().Add(time.Minute)

	const encoding OutcomeEncoding = 110741

	desired := []OutcomeEncoding{encoding}

	expectOperation := func(
		wanted []OutcomeEncoding,
		method string,
		encoding OutcomeEncoding,
	) {
		t.Helper()

		operation, exists, err :=
			state.nextOperation(wanted)

		if err != nil {
			t.Fatal(err)
		}

		if !exists ||
			operation.method != method ||
			operation.encoding != encoding {
			t.Fatalf(
				"unexpected operation: %+v exists=%v",
				operation,
				exists,
			)
		}
	}

	expectNone := func(wanted []OutcomeEncoding) {
		t.Helper()

		operation, exists, err :=
			state.nextOperation(wanted)

		if err != nil || exists {
			t.Fatalf(
				"expected no operation: %+v exists=%v err=%v",
				operation,
				exists,
				err,
			)
		}
	}

	expectNone(nil)

	expectOperation(
		desired,
		streamMethodSubscribe,
		encoding,
	)

	// Planning must not reserve physical capacity.
	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("planning consumed a permit")
	}

	_, err = state.beginSubscribe(
		ctx,
		encoding,
		deadline,
	)
	if err != nil {
		t.Fatal(err)
	}

	expectNone(desired)

	// Consumer leaves before subscribe ACK.
	expectNone(nil)

	ack := streamAcknowledgement{
		Method: streamMethodSubscribe,
		Subscription: streamSubscription{
			Type: streamChannelL2Book,
			Coin: "#110741",
		},
	}

	if err := state.acknowledge(
		ack,
		time.Now(),
	); err != nil {
		t.Fatal(err)
	}

	expectNone(desired)

	expectOperation(
		nil,
		streamMethodUnsubscribe,
		encoding,
	)

	_, err = state.beginUnsubscribe(
		encoding,
		deadline,
	)
	if err != nil {
		t.Fatal(err)
	}

	expectNone(nil)

	// Consumer returns during pending unsubscribe.
	// Do not send a duplicate subscribe.
	expectNone(desired)

	if admission.subscriptions.InFlight() != 1 {
		t.Fatal("pending unsubscribe released permit")
	}

	ack.Method = streamMethodUnsubscribe

	if err := state.acknowledge(
		ack,
		time.Now(),
	); err != nil {
		t.Fatal(err)
	}

	if _, _, err := state.nextOperation(desired); !errors.Is(err, ErrStreamInterestChanged) {
		t.Fatalf("same-connection reuse must reconnect: %v", err)
	}

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("unsubscribe ACK leaked permit")
	}
}

func TestStreamReconcilePrioritizesRemoval(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	state, err := newStreamSubscriptionState(admission)
	if err != nil {
		t.Fatal(err)
	}
	defer state.releaseAfterConnectionClosed()

	_, err = state.beginSubscribe(
		context.Background(),
		110741,
		time.Now().Add(time.Minute),
	)
	if err != nil {
		t.Fatal(err)
	}

	err = state.acknowledge(
		streamAcknowledgement{
			Method: streamMethodSubscribe,
			Subscription: streamSubscription{
				Type: streamChannelL2Book,
				Coin: "#110741",
			},
		},
		time.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}

	operation, exists, err := state.nextOperation(
		[]OutcomeEncoding{110750, 110740},
	)

	if err != nil {
		t.Fatal(err)
	}

	if !exists ||
		operation.method != streamMethodUnsubscribe ||
		operation.encoding != 110741 {
		t.Fatal("removal was not prioritized")
	}
}

func TestStreamReconcileDeterministicOrdering(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	state, err := newStreamSubscriptionState(admission)
	if err != nil {
		t.Fatal(err)
	}
	defer state.releaseAfterConnectionClosed()

	desired := []OutcomeEncoding{
		110751,
		110741,
		110740,
		110741,
	}

	for i := 0; i < 100; i++ {
		operation, exists, err :=
			state.nextOperation(desired)

		if err != nil {
			t.Fatal(err)
		}

		if !exists ||
			operation.method != streamMethodSubscribe ||
			operation.encoding != 110740 {
			t.Fatal("non-deterministic operation")
		}
	}

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("planning mutated physical capacity")
	}
}

func TestStreamReconcileCapacity(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	state, err := newStreamSubscriptionState(admission)
	if err != nil {
		t.Fatal(err)
	}
	defer state.releaseAfterConnectionClosed()

	ctx := context.Background()

	releases := make([]func(), 0)

	defer func() {
		for _, release := range releases {
			release()
		}
	}()

	for i := 0; i < defaultStreamMaxSubscriptions; i++ {
		release, err := admission.acquireSubscription(ctx)
		if err != nil {
			t.Fatal(err)
		}

		releases = append(releases, release)
	}

	_, exists, err := state.nextOperation(
		[]OutcomeEncoding{110741},
	)

	if err != nil || exists {
		t.Fatal("planned subscription despite full capacity")
	}

	releases[0]()

	operation, exists, err := state.nextOperation(
		[]OutcomeEncoding{110741},
	)

	if err != nil ||
		!exists ||
		operation.method != streamMethodSubscribe ||
		operation.encoding != 110741 {
		t.Fatal("did not plan subscription after capacity freed")
	}
}

func TestStreamReconcileInvalidInput(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	state, err := newStreamSubscriptionState(admission)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = state.nextOperation(
		[]OutcomeEncoding{110742},
	)

	if err == nil {
		t.Fatal("accepted invalid encoding")
	}

	oversized := make(
		[]OutcomeEncoding,
		defaultStreamMaxDesiredSubscriptions+1,
	)

	_, _, err = state.nextOperation(oversized)

	if !errors.Is(err, ErrStreamDesiredCapacity) {
		t.Fatalf("expected capacity rejection: %v", err)
	}

	state.releaseAfterConnectionClosed()

	_, _, err = state.nextOperation(
		[]OutcomeEncoding{110741},
	)

	if !errors.Is(err, ErrStreamInvalidTransition) {
		t.Fatalf("expected closed state rejection: %v", err)
	}
}
