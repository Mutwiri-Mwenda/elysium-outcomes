package hip4

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStreamSubscriptionStateLifecycle(t *testing.T) {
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
	encoding := OutcomeEncoding(110741)
	coin := Coin("#110741")
	deadline := time.Now().Add(time.Minute)

	request, err := state.beginSubscribe(
		ctx,
		encoding,
		deadline,
	)
	if err != nil {
		t.Fatal(err)
	}

	expected := `{"method":"subscribe","subscription":{"type":"l2Book","coin":"#110741"}}`

	if string(request) != expected {
		t.Fatalf("unexpected request: %s", request)
	}

	if admission.subscriptions.InFlight() != 1 {
		t.Fatal("expected one reserved permit")
	}

	// Duplicate subscribe must not reserve another permit.
	_, err = state.beginSubscribe(ctx, encoding, deadline)

	if !errors.Is(err, ErrStreamInvalidTransition) {
		t.Fatalf("expected duplicate rejection: %v", err)
	}

	// Snapshots cannot be delivered before acknowledgement.
	_, _, err = state.route(coin)

	if !errors.Is(err, ErrStreamInvalidTransition) {
		t.Fatalf("expected pending rejection: %v", err)
	}

	ack := streamAcknowledgement{
		Method: streamMethodSubscribe,
		Subscription: streamSubscription{
			Type: streamChannelL2Book,
			Coin: coin,
		},
	}

	if err := state.acknowledge(ack, time.Now()); err != nil {
		t.Fatal(err)
	}

	got, deliver, err := state.route(coin)

	if err != nil || !deliver || got != encoding {
		t.Fatal("active subscription was not routed")
	}

	// Duplicate acknowledgement is invalid.
	if err := state.acknowledge(
		ack,
		time.Now(),
	); !errors.Is(err, ErrStreamInvalidTransition) {
		t.Fatalf("expected duplicate ACK rejection: %v", err)
	}

	request, err = state.beginUnsubscribe(
		encoding,
		deadline,
	)
	if err != nil {
		t.Fatal(err)
	}

	expected = `{"method":"unsubscribe","subscription":{"type":"l2Book","coin":"#110741"}}`

	if string(request) != expected {
		t.Fatalf("unexpected request: %s", request)
	}

	if admission.subscriptions.InFlight() != 1 {
		t.Fatal("permit released before unsubscribe ACK")
	}

	// A returning consumer cannot duplicate a pending
	// physical subscription.
	_, err = state.beginSubscribe(ctx, encoding, deadline)

	if !errors.Is(err, ErrStreamInvalidTransition) {
		t.Fatalf("expected pending rejection: %v", err)
	}

	_, deliver, err = state.route(coin)

	if err != nil || deliver {
		t.Fatal("pending unsubscribe must suppress snapshots")
	}

	ack.Method = streamMethodUnsubscribe

	if err := state.acknowledge(ack, time.Now()); err != nil {
		t.Fatal(err)
	}

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("permit not released after unsubscribe ACK")
	}

	_, _, err = state.route(coin)

	if !errors.Is(err, ErrStreamUnexpectedSubscription) {
		t.Fatalf("expected unknown subscription: %v", err)
	}

	// Resubscribe after acknowledgement.
	if _, err := state.beginSubscribe(
		ctx,
		encoding,
		deadline,
	); err != nil {
		t.Fatal(err)
	}

	if admission.subscriptions.InFlight() != 1 {
		t.Fatal("resubscribe did not reserve permit")
	}

	state.releaseAfterConnectionClosed()
	state.releaseAfterConnectionClosed()

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("subscription permit leaked")
	}

	if _, err := state.beginSubscribe(
		ctx,
		encoding,
		deadline,
	); !errors.Is(err, ErrStreamInvalidTransition) {
		t.Fatalf("closed state accepted subscription: %v", err)
	}
}

func TestStreamSubscriptionStateTimeout(t *testing.T) {
	admission, err := newStreamAdmission()
	if err != nil {
		t.Fatal(err)
	}

	state, err := newStreamSubscriptionState(admission)
	if err != nil {
		t.Fatal(err)
	}
	defer state.releaseAfterConnectionClosed()

	deadline := time.Now().Add(time.Minute)

	_, err = state.beginSubscribe(
		context.Background(),
		110741,
		deadline,
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := state.checkDeadlines(
		deadline.Add(-time.Second),
	); err != nil {
		t.Fatal(err)
	}

	err = state.checkDeadlines(deadline)

	if !errors.Is(err, ErrStreamAcknowledgementTimeout) {
		t.Fatalf("expected acknowledgement timeout: %v", err)
	}

	ack := streamAcknowledgement{
		Method: streamMethodSubscribe,
		Subscription: streamSubscription{
			Type: streamChannelL2Book,
			Coin: "#110741",
		},
	}

	err = state.acknowledge(ack, deadline)

	if !errors.Is(err, ErrStreamAcknowledgementTimeout) {
		t.Fatalf("late acknowledgement accepted: %v", err)
	}

	if admission.subscriptions.InFlight() != 1 {
		t.Fatal("timeout prematurely released physical permit")
	}

	state.releaseAfterConnectionClosed()

	if admission.subscriptions.InFlight() != 0 {
		t.Fatal("connection cleanup leaked permit")
	}
}
