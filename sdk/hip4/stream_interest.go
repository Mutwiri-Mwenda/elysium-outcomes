package hip4

import (
	"errors"
	"sort"
)

// ErrStreamInterestGenerationExhausted prevents wrapping the monotonic interest generation counter.
var ErrStreamInterestGenerationExhausted = errors.New("stream interest generation exhausted")

// ErrStreamInterestChanged requires closing an ambiguous physical session before reusing a coin.
var ErrStreamInterestChanged = errors.New("physical stream belongs to an obsolete interest lifecycle")

type streamInterest struct {
	encoding   OutcomeEncoding
	generation uint64
}

func (r *streamRegistry) desiredInterests(network Network) []streamInterest {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]streamInterest, 0)
	for key, entry := range r.entries {
		if key.Network == network {
			out = append(out, streamInterest{key.Encoding, entry.generation})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].encoding < out[j].encoding })
	return out
}
func (r *streamRegistry) interestGeneration(key streamSubscriptionKey) uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.entries[key]; e != nil {
		return e.generation
	}
	return 0
}

// Lock order: registry -> store -> notifier. Notifications are bounded channel sends, never callbacks.
func (r *streamRegistry) publish(key streamSubscriptionKey, interest, connection uint64, book OrderBook) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.entries[key]
	if e == nil || e.generation != interest {
		return false, ErrStreamInterestChanged
	}
	return r.store.put(key, connection, book, interest)
}
func (r *streamRegistry) latest(key streamSubscriptionKey, interest uint64) (MarketObservation, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.entries[key]
	if e == nil || e.generation != interest {
		return MarketObservation{}, false
	}
	snap, exists, fresh := r.store.get(key)
	if !exists || snap.InterestGeneration != interest {
		return MarketObservation{}, false
	}
	return MarketObservation{Book: snap.Book, ReceivedAt: snap.ReceivedAt, Generation: snap.Generation, InterestGeneration: interest, Fresh: fresh}, true
}
