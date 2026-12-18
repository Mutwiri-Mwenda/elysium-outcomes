package hip4

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type streamSubscriptionPhase uint8

const (
	streamSubscribePending streamSubscriptionPhase = iota + 1
	streamSubscriptionActive
	streamUnsubscribePending
)

// ErrStreamInvalidTransition rejects an invalid physical subscription state transition.
var ErrStreamInvalidTransition = errors.New(
	"invalid stream subscription transition",
)

// ErrStreamAcknowledgementTimeout indicates that the expected subscription acknowledgement expired.
var ErrStreamAcknowledgementTimeout = errors.New(
	"stream acknowledgement timeout",
)

type streamPhysicalSubscription struct {
	encoding           OutcomeEncoding
	interestGeneration uint64
	phase              streamSubscriptionPhase
	deadline           time.Time
	release            func()
}

type streamSubscriptionState struct {
	admission *streamAdmission
	entries   map[Coin]*streamPhysicalSubscription
	closed    bool
	retired   map[Coin]OutcomeEncoding
}

func newStreamSubscriptionState(
	admission *streamAdmission,
) (*streamSubscriptionState, error) {
	if admission == nil {
		return nil, fmt.Errorf("stream admission is required")
	}

	return &streamSubscriptionState{
		admission: admission,
		retired:   make(map[Coin]OutcomeEncoding),
		entries: make(
			map[Coin]*streamPhysicalSubscription,
		),
	}, nil
}

func (s *streamSubscriptionState) beginSubscribe(
	ctx context.Context,
	encoding OutcomeEncoding,
	deadline time.Time,
	interest ...uint64,
) ([]byte, error) {
	if s.closed {
		return nil, ErrStreamInvalidTransition
	}

	if ctx == nil {
		return nil, fmt.Errorf("context is required")
	}

	if !deadline.After(time.Now()) {
		return nil, ErrStreamAcknowledgementTimeout
	}

	coin, err := encoding.Coin()
	if err != nil {
		return nil, err
	}

	if _, retired := s.retired[coin]; retired {
		return nil, ErrStreamInterestChanged
	}
	if _, exists := s.entries[coin]; exists {
		return nil, ErrStreamInvalidTransition
	}

	request, err := encodeBookSubscription(
		streamMethodSubscribe,
		encoding,
	)
	if err != nil {
		return nil, err
	}

	release, err := s.admission.acquireSubscription(ctx)
	if err != nil {
		return nil, err
	}

	generation := uint64(0)
	if len(interest) > 0 {
		generation = interest[0]
	}
	s.entries[coin] = &streamPhysicalSubscription{
		interestGeneration: generation,
		encoding:           encoding,
		phase:              streamSubscribePending,
		deadline:           deadline,
		release:            release,
	}

	return request, nil
}

func (s *streamSubscriptionState) beginUnsubscribe(
	encoding OutcomeEncoding,
	deadline time.Time,
) ([]byte, error) {
	if s.closed {
		return nil, ErrStreamInvalidTransition
	}

	if !deadline.After(time.Now()) {
		return nil, ErrStreamAcknowledgementTimeout
	}

	coin, err := encoding.Coin()
	if err != nil {
		return nil, err
	}

	entry, exists := s.entries[coin]

	if !exists ||
		entry.phase != streamSubscriptionActive {
		return nil, ErrStreamInvalidTransition
	}

	request, err := encodeBookSubscription(
		streamMethodUnsubscribe,
		encoding,
	)
	if err != nil {
		return nil, err
	}

	entry.phase = streamUnsubscribePending
	entry.deadline = deadline

	// Keep the physical permit until acknowledgement.
	return request, nil
}

func (s *streamSubscriptionState) acknowledge(
	ack streamAcknowledgement,
	now time.Time,
) error {
	if s.closed {
		return ErrStreamInvalidTransition
	}

	if ack.Subscription.Type != streamChannelL2Book {
		return ErrStreamInvalidTransition
	}

	coin := ack.Subscription.Coin
	entry, exists := s.entries[coin]

	if !exists {
		return ErrStreamUnexpectedSubscription
	}

	switch ack.Method {
	case streamMethodSubscribe:
		if entry.phase != streamSubscribePending {
			return ErrStreamInvalidTransition
		}

		if !now.Before(entry.deadline) {
			return ErrStreamAcknowledgementTimeout
		}

		entry.phase = streamSubscriptionActive
		entry.deadline = time.Time{}

	case streamMethodUnsubscribe:
		if entry.phase != streamUnsubscribePending {
			return ErrStreamInvalidTransition
		}

		if !now.Before(entry.deadline) {
			return ErrStreamAcknowledgementTimeout
		}

		delete(s.entries, coin)
		entry.release()
		if len(s.retired) >= defaultStreamMaxDesiredSubscriptions {
			return ErrStreamInterestChanged
		}
		s.retired[coin] = entry.encoding

	default:
		return ErrStreamInvalidTransition
	}

	return nil
}

func (s *streamSubscriptionState) checkDeadlines(
	now time.Time,
) error {
	for coin, entry := range s.entries {
		if entry.phase == streamSubscriptionActive {
			continue
		}

		if !now.Before(entry.deadline) {
			return fmt.Errorf(
				"%w: %s",
				ErrStreamAcknowledgementTimeout,
				coin,
			)
		}
	}

	return nil
}

func (s *streamSubscriptionState) route(
	coin Coin,
) (OutcomeEncoding, bool, error) {
	entry, exists := s.entries[coin]

	if !exists {
		if encoding, retired := s.retired[coin]; retired {
			return encoding, false, nil
		}
		return 0, false,
			ErrStreamUnexpectedSubscription
	}

	switch entry.phase {
	case streamSubscriptionActive:
		return entry.encoding, true, nil

	case streamUnsubscribePending:
		// In-flight snapshots may still arrive.
		// Do not deliver them to consumers.
		return entry.encoding, false, nil

	default:
		return 0, false,
			ErrStreamInvalidTransition
	}
}

// releaseAfterConnectionClosed must only be called
// after the physical connection has been closed.
func (s *streamSubscriptionState) releaseAfterConnectionClosed() {
	if s.closed {
		return
	}

	s.closed = true

	for coin, entry := range s.entries {
		entry.release()
		delete(s.entries, coin)
	}
}
