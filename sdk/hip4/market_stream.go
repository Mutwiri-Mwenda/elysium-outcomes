package hip4

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrMarketStreamClosed rejects use of a closed market stream.
var ErrMarketStreamClosed = errors.New(
	"market stream is closed",
)

// MarketStreamConfig configures shared market streaming.
//
// Zero values select the default storage limits.
type MarketStreamConfig struct {
	// SnapshotCapacity bounds distinct interested books across both networks (default and maximum 200).
	SnapshotCapacity int
	// SnapshotMaxAge bounds source and receipt age (default and maximum 15 seconds).
	SnapshotMaxAge time.Duration
}

// MarketObservation represents the latest accepted
// upstream market observation.
//
// Fresh indicates freshness at the time of retrieval.
// It does not guarantee that a price remains executable.
type MarketObservation struct {
	// Book contains a defensive copy of the accepted order book.
	Book OrderBook
	// ReceivedAt records the first receipt of the accepted observation; identical replays do not refresh it.
	ReceivedAt time.Time
	// Generation identifies the physical connection that supplied this observation.
	Generation uint64
	// InterestGeneration identifies this consumer-interest lifecycle, not an upstream protocol field.
	InterestGeneration uint64
	// Fresh reports freshness at retrieval time; it does not guarantee execution.
	Fresh bool
}

// MarketStream owns shared market streaming resources.
//
// Construct using NewMarketStream.
// A MarketStream must not be copied after construction.
type MarketStream struct {
	mu sync.Mutex

	clients  map[Network]*StreamClient
	registry *streamRegistry
	store    *streamSnapshotStore

	subscriptions map[*MarketSubscription]struct{}
	statuses      map[Network]MarketNetworkStatus

	running bool
	closed  bool

	cancel    context.CancelFunc
	done      chan struct{}
	closeOnce sync.Once
}

// NewMarketStream initializes shared market streaming
// resources without opening network connections.
func NewMarketStream(
	cfg MarketStreamConfig,
) (*MarketStream, error) {
	if cfg.SnapshotCapacity == 0 {
		cfg.SnapshotCapacity = defaultSnapshotCapacity
	}

	if cfg.SnapshotMaxAge == 0 {
		cfg.SnapshotMaxAge = defaultSnapshotMaxAge
	}

	if cfg.SnapshotCapacity <= 0 ||
		cfg.SnapshotCapacity > defaultSnapshotCapacity {
		return nil, fmt.Errorf(
			"invalid market stream snapshot capacity",
		)
	}

	if cfg.SnapshotMaxAge <= 0 ||
		cfg.SnapshotMaxAge > defaultSnapshotMaxAge {
		return nil, fmt.Errorf(
			"invalid market stream snapshot maximum age",
		)
	}

	mainnet, err := NewStreamClient(StreamConfig{
		Network: Mainnet,
	})
	if err != nil {
		return nil, err
	}

	testnet, err := NewStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		return nil, err
	}

	registry, err := newStreamRegistry(
		mainnet.admission,
	)
	if err != nil {
		return nil, err
	}

	store, err := newStreamSnapshotStore(
		cfg.SnapshotCapacity,
		cfg.SnapshotMaxAge,
	)
	if err != nil {
		return nil, err
	}

	registry.store = store
	registry.capacity = cfg.SnapshotCapacity
	return &MarketStream{
		statuses:      make(map[Network]MarketNetworkStatus),
		subscriptions: make(map[*MarketSubscription]struct{}),
		done:          make(chan struct{}),
		clients: map[Network]*StreamClient{
			Mainnet: mainnet,
			Testnet: testnet,
		},
		registry: registry,
		store:    store,
	}, nil
}
