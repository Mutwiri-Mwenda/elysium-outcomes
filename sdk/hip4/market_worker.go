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

	for {
		s.setWorkerStatus(network, MarketWorkerWaiting, nil)
		err := runMarketWorker(ctx, network, s.registry, func(ctx context.Context) error {
			session, cancel := context.WithCancel(ctx)
			done := make(chan struct{})
			go func() {
				defer close(done)
				ticker := time.NewTicker(marketWorkerInterestInterval)
				defer ticker.Stop()
				for {
					select {
					case <-session.Done():
						return
					case <-ticker.C:
						if len(s.registry.desired(network)) == 0 {
							cancel()
							return
						}
					}
				}
			}()
			s.setWorkerStatus(network, MarketWorkerRunning, nil)
			err := client.streamSnapshots(session, s.registry, s.store)
			idle := ctx.Err() == nil && session.Err() != nil
			cancel()
			<-done
			if idle {
				return nil
			}
			return err
		})
		if err != nil || ctx.Err() != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
}
