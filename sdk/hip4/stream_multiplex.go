package hip4

import (
	"context"
	"fmt"
	"time"

	"github.com/coder/websocket"
)

// Keep initial subscription batches below the
// default outgoing message burst.
const maxInitialStreamSubscriptions = 16

// streamMultiplexOnce runs a fixed set of subscriptions
// over one physical WebSocket connection.
//
// The session owns all subscription permits until
// its physical connection has closed.
func (c *StreamClient) streamMultiplexOnce(
	ctx context.Context,
	encodings []OutcomeEncoding,
	onBook func(OutcomeEncoding, OrderBook) error,
) error {
	if ctx == nil {
		return fmt.Errorf("context is required")
	}

	if onBook == nil {
		return fmt.Errorf("order book handler is required")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if len(encodings) == 0 ||
		len(encodings) > maxInitialStreamSubscriptions {
		return fmt.Errorf("invalid subscription batch size")
	}

	subscriptions := make(map[Coin]OutcomeEncoding)
	requests := make([][]byte, 0, len(encodings))

	for _, encoding := range encodings {
		coin, err := encoding.Coin()
		if err != nil {
			return err
		}

		if _, exists := subscriptions[coin]; exists {
			continue
		}

		request, err := encodeBookSubscription(
			streamMethodSubscribe,
			encoding,
		)
		if err != nil {
			return err
		}

		subscriptions[coin] = encoding
		requests = append(requests, request)
	}

	releases := make([]func(), 0, len(subscriptions))

	defer func() {
		for _, release := range releases {
			release()
		}
	}()

	for range subscriptions {
		release, err := c.admission.acquireSubscription(ctx)
		if err != nil {
			return err
		}

		releases = append(releases, release)
	}

	sessionCtx, cancelSession := context.WithCancelCause(ctx)
	defer cancelSession(nil)

	managed, err := c.connectAdmitted(sessionCtx)
	if err != nil {
		return err
	}
	defer managed.Close()

	conn := managed.conn

	for _, request := range requests {
		if err := c.writeStreamMessage(
			sessionCtx,
			conn,
			request,
		); err != nil {
			return newStreamFailure(
				streamFailureWrite,
				"subscribe to multiplexed stream",
				err,
			)
		}
	}

	heartbeatDone := make(chan struct{})

	go func() {
		defer close(heartbeatDone)

		err := c.runHeartbeat(
			sessionCtx,
			conn,
			DefaultStreamHeartbeatInterval,
		)
		if err != nil {
			cancelSession(err)
		}
	}()

	defer func() {
		cancelSession(nil)
		<-heartbeatDone
	}()

	err = c.readMultiplexedBooks(
		sessionCtx,
		conn,
		subscriptions,
		onBook,
	)

	cancelSession(err)

	return context.Cause(sessionCtx)
}

func (c *StreamClient) readMultiplexedBooks(
	ctx context.Context,
	conn *websocket.Conn,
	subscriptions map[Coin]OutcomeEncoding,
	onBook func(OutcomeEncoding, OrderBook) error,
) error {
	acknowledged := make(map[Coin]OutcomeEncoding)

	// Bound the initial acknowledgement phase.
	ackDeadline := time.Now().Add(c.readTimeout)

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		timeout := c.readTimeout

		if len(acknowledged) != len(subscriptions) {
			remaining := time.Until(ackDeadline)

			if remaining <= 0 {
				return newStreamFailure(
					streamFailureProtocol,
					"await subscription acknowledgements",
					fmt.Errorf("acknowledgement deadline exceeded"),
				)
			}

			if remaining < timeout {
				timeout = remaining
			}
		}

		readCtx, cancelRead := context.WithTimeout(
			ctx,
			timeout,
		)

		messageType, data, err := conn.Read(readCtx)
		cancelRead()

		if err != nil {
			return newStreamFailure(
				streamFailureRead,
				"read multiplexed stream",
				err,
			)
		}

		if messageType != websocket.MessageText {
			return newStreamFailure(
				streamFailureProtocol,
				"decode multiplexed message",
				fmt.Errorf("unexpected message type"),
			)
		}

		envelope, err := decodeStreamEnvelope(data)
		if err != nil {
			return newStreamFailure(
				streamFailureProtocol,
				"decode multiplexed envelope",
				err,
			)
		}

		switch envelope.Channel {
		case streamChannelAck:
			ack, err := decodeStreamAcknowledgement(envelope)
			if err != nil {
				return newStreamFailure(
					streamFailureProtocol,
					"decode acknowledgement",
					err,
				)
			}

			coin := ack.Subscription.Coin

			encoding, exists := subscriptions[coin]

			if !exists || ack.Method != streamMethodSubscribe {
				return newStreamFailure(
					streamFailureProtocol,
					"validate acknowledgement",
					ErrStreamUnexpectedSubscription,
				)
			}

			acknowledged[coin] = encoding

		case streamChannelPong:
			continue

		case streamChannelError:
			return newStreamFailure(
				streamFailureUpstream,
				"multiplexed stream",
				fmt.Errorf("upstream rejected stream operation"),
			)

		case streamChannelL2Book:
			encoding, book, err :=
				c.routeStreamOrderBook(
					envelope,
					acknowledged,
				)

			if err != nil {
				return newStreamFailure(
					streamFailureProtocol,
					"route multiplexed order book",
					err,
				)
			}

			if err := ctx.Err(); err != nil {
				return err
			}

			if err := onBook(encoding, book); err != nil {
				return newStreamFailure(
					streamFailureConsumer,
					"deliver multiplexed order book",
					err,
				)
			}

		default:
			continue
		}
	}
}
