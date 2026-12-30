package hip4

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrMarketStreamAlreadyRunning rejects restarting a single-lifecycle stream.
var ErrMarketStreamAlreadyRunning = errors.New(
	"market stream has already started",
)

// Run starts the network supervisors and blocks until
// the stream is cancelled or all supervisors terminate.
//
// A MarketStream has a single lifecycle and cannot
// be restarted after shutdown.
func (s *MarketStream) Run(ctx context.Context) error {
	return s.run(ctx, s.runNetworkWorker)
}

func (s *MarketStream) run(
	ctx context.Context,
	worker func(context.Context, Network) error,
) error {
	if ctx == nil {
		return fmt.Errorf("context is required")
	}

	if worker == nil {
		return fmt.Errorf("network worker is required")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()

	if s.closed {
		s.mu.Unlock()
		return ErrMarketStreamClosed
	}

	if s.running {
		s.mu.Unlock()
		return ErrMarketStreamAlreadyRunning
	}

	runCtx, cancel := context.WithCancel(ctx)

	s.running = true
	s.cancel = cancel

	s.mu.Unlock()

	defer s.finishRun()

	type workerResult struct {
		network Network
		err     error
	}

	results := make(chan workerResult, 2)

	var workers sync.WaitGroup

	for _, network := range []Network{
		Mainnet,
		Testnet,
	} {
		workers.Add(1)

		go func(network Network) {
			defer workers.Done()

			s.setWorkerStatus(
				network,
				MarketWorkerWaiting,
				nil,
			)

			err := worker(runCtx, network)

			switch {
			case err == nil:
				s.setWorkerStatus(
					network,
					MarketWorkerStopped,
					nil,
				)

			case runCtx.Err() != nil &&
				errors.Is(err, runCtx.Err()):
				s.setWorkerStatus(
					network,
					MarketWorkerStopped,
					nil,
				)

			default:
				s.setWorkerStatus(
					network,
					MarketWorkerFailed,
					err,
				)
			}

			results <- workerResult{
				network: network,
				err:     err,
			}
		}(network)
	}

	var failures []error

	for i := 0; i < 2; i++ {
		result := <-results

		if result.err != nil &&
			!errors.Is(result.err, context.Canceled) {
			failures = append(
				failures,
				fmt.Errorf(
					"%s worker: %w",
					result.network,
					result.err,
				),
			)
		}
	}

	workers.Wait()

	if err := errors.Join(failures...); err != nil {
		return err
	}

	return runCtx.Err()
}

// finishRun completes shutdown after workers terminate.
func (s *MarketStream) finishRun() {
	s.beginShutdown()
	close(s.done)
}

// beginShutdown prevents new subscriptions and closes
// existing subscriptions without holding the stream
// mutex during subscription cleanup.
func (s *MarketStream) beginShutdown() {
	s.closeOnce.Do(func() {
		s.mu.Lock()

		s.closed = true

		cancel := s.cancel

		subscriptions := make(
			[]*MarketSubscription,
			0,
			len(s.subscriptions),
		)

		for subscription := range s.subscriptions {
			subscriptions = append(
				subscriptions,
				subscription,
			)
		}

		s.mu.Unlock()

		if cancel != nil {
			cancel()
		}

		for _, subscription := range subscriptions {
			subscription.Close()
		}
	})
}

// Close shuts down the stream and waits for any
// running network supervisors to terminate.
//
// Close is safe to call repeatedly and concurrently.
func (s *MarketStream) Close() {
	s.beginShutdown()

	s.mu.Lock()
	running := s.running
	s.mu.Unlock()

	if running {
		<-s.done
	}
}
