package hip4

import (
	"context"
	"fmt"
	"time"
)

const marketWorkerInterestInterval = 200 * time.Millisecond

// runMarketWorker waits for consumer interest before
// starting a network streaming session.
//
// The session owns its bounded reconnection policy.
// Terminal failures are returned to the supervisor's
// caller rather than silently restarted.
func runMarketWorker(
	ctx context.Context,
	network Network,
	registry *streamRegistry,
	runSession func(context.Context) error,
) error {
	if ctx == nil {
		return fmt.Errorf("context is required")
	}

	if !validSnapshotNetwork(network) {
		return fmt.Errorf("invalid worker network")
	}

	if registry == nil {
		return fmt.Errorf("registry is required")
	}

	if runSession == nil {
		return fmt.Errorf("session runner is required")
	}

	ticker := time.NewTicker(
		marketWorkerInterestInterval,
	)
	defer ticker.Stop()

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		if len(registry.desired(network)) > 0 {
			return runSession(ctx)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()

		case <-ticker.C:
			// Recheck current consumer interest.
		}
	}
}

// runNetworkWorker connects the supervisor to the
// existing streaming and snapshot infrastructure.
func (s *MarketStream) runNetworkWorker(
	ctx context.Context,
	network Network,
) error {
	client, exists := s.clients[network]

	if !exists {
		return fmt.Errorf(
			"unsupported worker network: %q",
			network,
		)
	}

	return runMarketWorker(
		ctx,
		network,
		s.registry,
		func(ctx context.Context) error {
			s.setWorkerStatus(
				network,
				MarketWorkerRunning,
				nil,
			)

			return client.streamSnapshots(
				ctx,
				s.registry,
				s.store,
			)
		},
	)
}
