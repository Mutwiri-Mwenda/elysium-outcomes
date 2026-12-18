package hip4

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

const defaultSnapshotMaxWatchers = 1000

// ErrSnapshotWatcherCapacity bounds coalesced notification consumers.
var ErrSnapshotWatcherCapacity = errors.New(
	"snapshot watcher capacity exceeded",
)

type streamSnapshotNotifier struct {
	mu sync.Mutex

	watchers map[streamSubscriptionKey]map[chan struct{}]struct{}

	count    int
	capacity int
}

func newStreamSnapshotNotifier(
	capacity int,
) (*streamSnapshotNotifier, error) {
	if capacity <= 0 ||
		capacity > defaultSnapshotMaxWatchers {
		return nil, fmt.Errorf(
			"invalid snapshot watcher capacity",
		)
	}

	return &streamSnapshotNotifier{
		watchers: make(
			map[streamSubscriptionKey]map[chan struct{}]struct{},
		),
		capacity: capacity,
	}, nil
}

func (n *streamSnapshotNotifier) subscribe(
	ctx context.Context,
	key streamSubscriptionKey,
) (<-chan struct{}, func(), error) {
	if ctx == nil {
		return nil, nil, fmt.Errorf(
			"context is required",
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	if !validSnapshotNetwork(key.Network) {
		return nil, nil, fmt.Errorf(
			"invalid snapshot network",
		)
	}

	if _, err := key.Encoding.Coin(); err != nil {
		return nil, nil, err
	}

	n.mu.Lock()
	defer n.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	if n.count >= n.capacity {
		return nil, nil, ErrSnapshotWatcherCapacity
	}

	channel := make(chan struct{}, 1)

	group := n.watchers[key]

	if group == nil {
		group = make(map[chan struct{}]struct{})
		n.watchers[key] = group
	}

	group[channel] = struct{}{}
	n.count++

	var once sync.Once

	release := func() {
		once.Do(func() {
			n.remove(key, channel)
		})
	}

	return channel, release, nil
}

func (n *streamSnapshotNotifier) remove(
	key streamSubscriptionKey,
	channel chan struct{},
) {
	n.mu.Lock()
	defer n.mu.Unlock()

	group := n.watchers[key]

	if _, exists := group[channel]; !exists {
		return
	}

	delete(group, channel)
	n.count--

	if len(group) == 0 {
		delete(n.watchers, key)
	}

	close(channel)
}

func signalSnapshotWatchers(
	group map[chan struct{}]struct{},
) {
	for channel := range group {
		select {
		case channel <- struct{}{}:
		default:
			// A notification is already pending.
			// Consumers retrieve the latest snapshot.
		}
	}
}

func (n *streamSnapshotNotifier) publish(
	key streamSubscriptionKey,
) {
	n.mu.Lock()
	defer n.mu.Unlock()

	signalSnapshotWatchers(n.watchers[key])
}

func (n *streamSnapshotNotifier) publishNetwork(
	network Network,
) {
	n.mu.Lock()
	defer n.mu.Unlock()

	for key, group := range n.watchers {
		if key.Network == network {
			signalSnapshotWatchers(group)
		}
	}
}

func (n *streamSnapshotNotifier) size() int {
	n.mu.Lock()
	defer n.mu.Unlock()

	return n.count
}
