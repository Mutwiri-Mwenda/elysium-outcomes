package hip4

import (
	"fmt"
	"time"
)

// MarketWorkerState describes the network worker lifecycle.
type MarketWorkerState string

const (
	// MarketWorkerIdle means the supervisor has not started.
	MarketWorkerIdle MarketWorkerState = "idle"
	// MarketWorkerWaiting means the supervisor is waiting for consumer interest.
	MarketWorkerWaiting MarketWorkerState = "waiting"
	// MarketWorkerRunning means the worker is active, independently of connection health.
	MarketWorkerRunning MarketWorkerState = "running"
	// MarketWorkerFailed means bounded retries ended or a terminal protocol failure occurred.
	MarketWorkerFailed MarketWorkerState = "failed"
	// MarketWorkerStopped means the supervisor has terminated.
	MarketWorkerStopped MarketWorkerState = "stopped"
)

// MarketNetworkStatus describes a network worker.
//
// Running does not imply connection health or
// observation freshness.
type MarketNetworkStatus struct {
	// Connected means a physical WebSocket has completed its handshake; it does not imply a fresh book.
	Connected bool
	// ConnectionGeneration identifies the latest attempted physical session.
	ConnectionGeneration uint64
	// Network identifies the source network.
	Network Network
	// State describes the worker lifecycle, independently of book freshness.
	State MarketWorkerState
	// ChangedAt records the latest worker lifecycle transition.
	ChangedAt time.Time
	// Err contains a terminal worker error, if any.
	Err error
}

// Status returns the current network worker status.
func (s *MarketStream) Status(
	network Network,
) (MarketNetworkStatus, error) {
	if !validSnapshotNetwork(network) {
		return MarketNetworkStatus{}, fmt.Errorf(
			"unsupported market network: %q",
			network,
		)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	status, exists := s.statuses[network]

	if !exists {
		state := MarketWorkerIdle

		if s.closed {
			state = MarketWorkerStopped
		}

		return MarketNetworkStatus{
			Network: network,
			State:   state,
		}, nil
	}

	status.Connected, status.ConnectionGeneration = s.store.connection(network)
	return status, nil
}

// setWorkerStatus records a lifecycle transition
// and notifies affected consumers.
func (s *MarketStream) setWorkerStatus(
	network Network,
	state MarketWorkerState,
	err error,
) {
	s.mu.Lock()

	s.statuses[network] = MarketNetworkStatus{
		Network:   network,
		State:     state,
		ChangedAt: time.Now(),
		Err:       err,
	}

	s.mu.Unlock()

	s.store.notifier.publishNetwork(network)
}
