package hip4

import (
	"fmt"
	"time"
)

// MarketWorkerState describes the network worker lifecycle.
type MarketWorkerState string

const (
	MarketWorkerIdle    MarketWorkerState = "idle"
	MarketWorkerWaiting MarketWorkerState = "waiting"
	MarketWorkerRunning MarketWorkerState = "running"
	MarketWorkerFailed  MarketWorkerState = "failed"
	MarketWorkerStopped MarketWorkerState = "stopped"
)

// MarketNetworkStatus describes a network worker.
//
// Running does not imply connection health or
// observation freshness.
type MarketNetworkStatus struct {
	Network   Network
	State     MarketWorkerState
	ChangedAt time.Time
	Err       error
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
