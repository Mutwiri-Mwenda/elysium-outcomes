package hip4

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
)

const (
	defaultStreamMaxReferences           = 10000
	defaultStreamMaxDesiredSubscriptions = 200
)

// ErrStreamReferenceCapacity bounds total consumer references.
var ErrStreamReferenceCapacity = errors.New(
	"stream reference capacity exhausted",
)

// ErrStreamDesiredCapacity bounds distinct interested books.
var ErrStreamDesiredCapacity = errors.New(
	"desired stream subscription capacity exhausted",
)

type streamSubscriptionKey struct {
	Network  Network
	Encoding OutcomeEncoding
}

type streamRegistryEntry struct {
	references int
	generation uint64
}

// streamRegistry tracks consumer interest independently
// of physical upstream subscription ownership.
type streamRegistry struct {
	mu sync.Mutex

	entries    map[streamSubscriptionKey]*streamRegistryEntry
	references int
	changed    chan struct{}
	generation uint64
	capacity   int
	store      *streamSnapshotStore
}

func newStreamRegistry(
	admission *streamAdmission,
) (*streamRegistry, error) {
	if admission == nil {
		return nil, fmt.Errorf("stream admission is required")
	}

	return &streamRegistry{
		entries: make(
			map[streamSubscriptionKey]*streamRegistryEntry,
		),
		changed:  make(chan struct{}, 1),
		capacity: defaultStreamMaxDesiredSubscriptions,
	}, nil
}

// notifyChanged coalesces registry changes.
// Notifications are hints; consumers must read the
// current desired state rather than count notifications.
func (r *streamRegistry) notifyChanged() {
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

func (r *streamRegistry) acquire(
	ctx context.Context,
	key streamSubscriptionKey,
) (func(), error) {
	if ctx == nil {
		return nil, fmt.Errorf("context is required")
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	switch key.Network {
	case Mainnet, Testnet:
	default:
		return nil, fmt.Errorf("unsupported stream network")
	}

	if _, err := key.Encoding.Coin(); err != nil {
		return nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if r.references >= defaultStreamMaxReferences {
		return nil, ErrStreamReferenceCapacity
	}

	entry, exists := r.entries[key]

	if !exists {
		if len(r.entries) >= r.capacity {
			return nil, ErrStreamDesiredCapacity
		}

		if r.generation == ^uint64(0) {
			return nil, ErrStreamInterestGenerationExhausted
		}
		r.generation++
		entry = &streamRegistryEntry{generation: r.generation}
		r.entries[key] = entry
	}

	entry.references++
	r.references++

	if !exists {
		r.notifyChanged()
	}

	var once sync.Once

	return func() {
		once.Do(func() {
			r.release(key)
		})
	}, nil
}

func (r *streamRegistry) release(
	key streamSubscriptionKey,
) {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, exists := r.entries[key]
	if !exists {
		return
	}

	entry.references--
	r.references--

	if entry.references == 0 {
		delete(r.entries, key)
		if r.store != nil {
			r.store.remove(key)
		}
		r.notifyChanged()
	}
}

func (r *streamRegistry) desired(
	network Network,
) []OutcomeEncoding {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := make([]OutcomeEncoding, 0)

	for key := range r.entries {
		if key.Network == network {
			result = append(result, key.Encoding)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i] < result[j]
	})

	return result
}

func (r *streamRegistry) referenceCount(
	key streamSubscriptionKey,
) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, exists := r.entries[key]
	if !exists {
		return 0
	}

	return entry.references
}
