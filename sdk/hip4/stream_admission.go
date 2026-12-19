package hip4

import (
	"context"
	"errors"
	"sync"

	"golang.org/x/time/rate"
)

const (
	defaultStreamMaxConnections   = 2
	defaultStreamConnectionsRate  = 20
	defaultStreamConnectionBurst  = 2
	defaultStreamMaxSubscriptions = 200
	defaultStreamMessagesRate     = 1200
	defaultStreamMessageBurst     = 20
)

var (
	// ErrStreamConnectionCapacity indicates that the process connection limit is occupied.
	ErrStreamConnectionCapacity = errors.New(
		"stream connection capacity exhausted",
	)

	// ErrStreamConnectionRate indicates that the process connection-attempt budget is exhausted.
	ErrStreamConnectionRate = errors.New(
		"stream connection rate exhausted",
	)

	// ErrStreamSubscriptionCapacity indicates that physical subscription capacity is occupied.
	ErrStreamSubscriptionCapacity = errors.New(
		"stream subscription capacity exhausted",
	)

	// ErrStreamMessageRate indicates that the upstream message budget is exhausted.
	ErrStreamMessageRate = errors.New(
		"stream message rate exhausted",
	)
)

// streamAdmission coordinates process-local WebSocket
// resources independently of HTTP request admission.
type streamAdmission struct {
	activitySlots *concurrencyLimiter
	activityRate  *rate.Limiter
	connections   *concurrencyLimiter
	subscriptions *concurrencyLimiter

	connectionRate *rate.Limiter
	messageRate    *rate.Limiter
}

func newStreamAdmission() (*streamAdmission, error) {
	connections, err := newConcurrencyLimiter(
		defaultStreamMaxConnections,
	)
	if err != nil {
		return nil, err
	}

	subscriptions, err := newConcurrencyLimiter(
		defaultStreamMaxSubscriptions,
	)
	if err != nil {
		return nil, err
	}

	// Keep both long-lived book permits available. Together the two pools
	// allow at most 4 sockets and 20+2+5+2 attempts per minute including bursts.
	slots, err := newConcurrencyLimiter(2)
	if err != nil {
		return nil, err
	}
	return &streamAdmission{
		activitySlots: slots, activityRate: rate.NewLimiter(rate.Limit(5.0/60), 2),
		connections:   connections,
		subscriptions: subscriptions,

		connectionRate: rate.NewLimiter(
			rate.Limit(
				float64(defaultStreamConnectionsRate)/60,
			),
			defaultStreamConnectionBurst,
		),

		messageRate: rate.NewLimiter(
			rate.Limit(
				float64(defaultStreamMessagesRate)/60,
			),
			defaultStreamMessageBurst,
		),
	}, nil
}

// acquireConnection reserves capacity for a physical
// connection attempt and its subsequent lifetime.
//
// Failed connection attempts still consume rate capacity.
// The caller must release the permit after closing
// the connection or after a failed dial.
func (a *streamAdmission) acquireConnection(
	ctx context.Context,
) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	release, acquired, err :=
		a.connections.TryAcquire()

	if err != nil {
		return nil, err
	}

	if !acquired {
		return nil, ErrStreamConnectionCapacity
	}

	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}

	if !a.connectionRate.Allow() {
		release()
		return nil, ErrStreamConnectionRate
	}

	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}

	return release, nil
}

// acquireSubscription reserves one subscription permit.
// Duplicate subscriptions must be deduplicated by
// the subscription registry before calling this method.
func (a *streamAdmission) acquireSubscription(
	ctx context.Context,
) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	release, acquired, err :=
		a.subscriptions.TryAcquire()

	if err != nil {
		return nil, err
	}

	if !acquired {
		return nil, ErrStreamSubscriptionCapacity
	}

	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}

	return release, nil
}

// admitMessage consumes one outgoing message token.
// Tokens are not refunded after failed writes.
func (a *streamAdmission) admitMessage(
	ctx context.Context,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if !a.messageRate.Allow() {
		return ErrStreamMessageRate
	}

	return ctx.Err()
}

var (
	defaultStreamAdmissionOnce sync.Once
	defaultStreamAdmission     *streamAdmission
	defaultStreamAdmissionErr  error
)

func getDefaultStreamAdmission() (*streamAdmission, error) {
	defaultStreamAdmissionOnce.Do(func() {
		defaultStreamAdmission,
			defaultStreamAdmissionErr = newStreamAdmission()
	})

	return defaultStreamAdmission,
		defaultStreamAdmissionErr
}
