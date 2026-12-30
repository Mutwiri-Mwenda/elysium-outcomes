package hip4

import (
	"fmt"
	"sort"
)

type streamSubscriptionOperation struct {
	method     string
	encoding   OutcomeEncoding
	generation uint64
}

// nextOperation compares desired subscriptions with
// physical state without mutating either.
//
// Only one operation is returned at a time so the
// session can control write pacing and admission.
func (s *streamSubscriptionState) nextOperation(
	desired []OutcomeEncoding,
) (streamSubscriptionOperation, bool, error) {
	interests := make([]streamInterest, 0, len(desired))
	for _, encoding := range desired {
		interests = append(interests, streamInterest{encoding: encoding})
	}
	return s.nextInterestOperation(interests)
}
func (s *streamSubscriptionState) nextInterestOperation(desired []streamInterest) (streamSubscriptionOperation, bool, error) {
	var operation streamSubscriptionOperation

	if s.closed {
		return operation, false, ErrStreamInvalidTransition
	}

	if len(desired) > defaultStreamMaxDesiredSubscriptions {
		return operation, false, ErrStreamDesiredCapacity
	}

	wanted := make(map[Coin]streamInterest, len(desired))

	for _, interest := range desired {
		coin, err := interest.encoding.Coin()
		if err != nil {
			return operation, false, err
		}

		wanted[coin] = interest
	}

	// Acknowledgements carry no local epoch. Reusing a coin on this connection cannot attribute delayed messages safely.
	for coin, interest := range wanted {
		if entry := s.entries[coin]; entry != nil && entry.interestGeneration != interest.generation {
			return operation, false, ErrStreamInterestChanged
		}
		if _, retired := s.retired[coin]; retired {
			return operation, false, ErrStreamInterestChanged
		}
	}
	if len(s.retired) >= defaultStreamMaxDesiredSubscriptions {
		return operation, false, ErrStreamInterestChanged
	}
	// Prioritize removing subscriptions that no
	// longer have interested consumers.
	removals := make([]OutcomeEncoding, 0)

	for coin, entry := range s.entries {
		if entry.phase != streamSubscriptionActive {
			continue
		}

		if _, exists := wanted[coin]; !exists {
			removals = append(
				removals,
				entry.encoding,
			)
		}
	}

	sort.Slice(removals, func(i, j int) bool {
		return removals[i] < removals[j]
	})

	if len(removals) > 0 {
		return streamSubscriptionOperation{
			method:   streamMethodUnsubscribe,
			encoding: removals[0],
		}, true, nil
	}

	// Pending subscriptions retain their permits.
	// Wait for acknowledgements before adding more
	// if physical capacity is exhausted.
	if s.admission.subscriptions.InFlight() >=
		s.admission.subscriptions.Capacity() {
		return operation, false, nil
	}

	additions := make([]OutcomeEncoding, 0)

	for coin, interest := range wanted {
		if _, exists := s.entries[coin]; !exists {
			additions = append(additions, interest.encoding)
		}
	}

	sort.Slice(additions, func(i, j int) bool {
		return additions[i] < additions[j]
	})

	if len(additions) > 0 {
		return streamSubscriptionOperation{
			method:     streamMethodSubscribe,
			encoding:   additions[0],
			generation: wanted[mustStreamCoin(additions[0])].generation,
		}, true, nil
	}

	return operation, false, nil
}

func (o streamSubscriptionOperation) validate() error {
	switch o.method {
	case streamMethodSubscribe, streamMethodUnsubscribe:
	default:
		return fmt.Errorf(
			"unsupported subscription operation: %q",
			o.method,
		)
	}

	_, err := o.encoding.Coin()
	return err
}

func mustStreamCoin(encoding OutcomeEncoding) Coin { coin, _ := encoding.Coin(); return coin }
