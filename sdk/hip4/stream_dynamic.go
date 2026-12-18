package hip4

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/coder/websocket"
)

const (
	streamReconcileInterval = 200 * time.Millisecond
	streamAckTimeout        = 10 * time.Second
	streamIncomingCapacity  = 16
)

type streamIncomingMessage struct {
	envelope streamEnvelope
	err      error
}

// streamDynamicOnce owns one physical connection.
// Desired subscriptions may change throughout its lifetime.
func (c *StreamClient) streamDynamicOnce(ctx context.Context, registry *streamRegistry, onBook func(OutcomeEncoding, OrderBook) error) error {
	if onBook == nil {
		return fmt.Errorf("order book handler is required")
	}
	return c.streamDynamicOnceInterested(ctx, registry, func(e OutcomeEncoding, _ uint64, b OrderBook) error { return onBook(e, b) })
}
func (c *StreamClient) streamDynamicOnceInterested(
	ctx context.Context,
	registry *streamRegistry,
	onBook func(OutcomeEncoding, uint64, OrderBook) error,
	connected ...func(),
) error {
	if ctx == nil {
		return fmt.Errorf("context is required")
	}

	if registry == nil {
		return fmt.Errorf("registry is required")
	}

	if onBook == nil {
		return fmt.Errorf("order book handler is required")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	state, err := newStreamSubscriptionState(c.admission)
	if err != nil {
		return err
	}

	defer state.releaseAfterConnectionClosed()

	sessionCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	managed, err := c.connectAdmitted(sessionCtx)
	if err != nil {
		return err
	}

	defer managed.Close()
	for _, notify := range connected {
		notify()
	}

	incoming := make(
		chan streamIncomingMessage,
		streamIncomingCapacity,
	)

	readerDone := make(chan struct{})

	go func() {
		defer close(readerDone)

		c.readDynamicMessages(
			sessionCtx,
			managed.conn,
			incoming,
		)
	}()

	defer func() {
		cancel()
		managed.Close()
		<-readerDone
	}()

	reconcileTicker := time.NewTicker(
		streamReconcileInterval,
	)
	defer reconcileTicker.Stop()

	heartbeatTicker := time.NewTicker(
		DefaultStreamHeartbeatInterval,
	)
	defer heartbeatTicker.Stop()

	heartbeat, err := encodeStreamHeartbeat()
	if err != nil {
		return err
	}

	// Attempt initial reconciliation immediately.
	if err := c.reconcileDynamic(
		sessionCtx,
		managed.conn,
		registry,
		state,
	); err != nil {
		return err
	}

	for {
		if err := sessionCtx.Err(); err != nil {
			return err
		}

		if err := state.checkDeadlines(time.Now()); err != nil {
			return newStreamFailure(
				streamFailureProtocol,
				"dynamic acknowledgement deadline",
				err,
			)
		}

		select {
		case <-sessionCtx.Done():
			return sessionCtx.Err()

		case <-reconcileTicker.C:
			if err := c.reconcileDynamic(
				sessionCtx,
				managed.conn,
				registry,
				state,
			); err != nil {
				return err
			}

		case <-heartbeatTicker.C:
			if err := c.writeStreamMessage(
				sessionCtx,
				managed.conn,
				heartbeat,
			); err != nil {
				return newStreamFailure(
					streamFailureWrite,
					"dynamic heartbeat",
					err,
				)
			}

		case message := <-incoming:
			if message.err != nil {
				return message.err
			}

			if err := c.handleDynamicMessageInterested(
				sessionCtx,
				registry,
				state,
				message.envelope,
				onBook,
			); err != nil {
				return err
			}
		}
	}
}

func (c *StreamClient) readDynamicMessages(
	ctx context.Context,
	conn *websocket.Conn,
	incoming chan<- streamIncomingMessage,
) {
	deliver := func(message streamIncomingMessage) bool {
		select {
		case <-ctx.Done():
			return false
		case incoming <- message:
			return true
		}
	}

	for {
		readCtx, cancel := context.WithTimeout(
			ctx,
			c.readTimeout,
		)

		messageType, data, err := conn.Read(readCtx)
		cancel()

		if err != nil {
			deliver(streamIncomingMessage{
				err: newStreamFailure(
					streamFailureRead,
					"read dynamic stream",
					err,
				),
			})
			return
		}

		if messageType != websocket.MessageText {
			deliver(streamIncomingMessage{
				err: newStreamFailure(
					streamFailureProtocol,
					"decode dynamic message",
					fmt.Errorf("unexpected message type"),
				),
			})
			return
		}

		envelope, err := decodeStreamEnvelope(data)
		if err != nil {
			deliver(streamIncomingMessage{
				err: newStreamFailure(
					streamFailureProtocol,
					"decode dynamic envelope",
					err,
				),
			})
			return
		}

		if !deliver(streamIncomingMessage{
			envelope: envelope,
		}) {
			return
		}
	}
}

func (c *StreamClient) reconcileDynamic(
	ctx context.Context,
	conn *websocket.Conn,
	registry *streamRegistry,
	state *streamSubscriptionState,
) error {
	operation, exists, err := state.nextInterestOperation(
		registry.desiredInterests(c.network),
	)
	if err != nil {
		return err
	}

	if !exists {
		return nil
	}

	if err := operation.validate(); err != nil {
		return err
	}

	deadline := time.Now().Add(streamAckTimeout)

	var request []byte

	switch operation.method {
	case streamMethodSubscribe:
		request, err = state.beginSubscribe(
			ctx,
			operation.encoding,
			deadline,
			operation.generation,
		)

		// Another session may have acquired capacity
		// after the advisory reconciliation check.
		if errors.Is(err, ErrStreamSubscriptionCapacity) {
			return nil
		}

	case streamMethodUnsubscribe:
		request, err = state.beginUnsubscribe(
			operation.encoding,
			deadline,
		)

	default:
		return ErrStreamInvalidTransition
	}

	if err != nil {
		return err
	}

	// Any failed write terminates the session.
	// Never assume the upstream operation was not received.
	if err := c.writeStreamMessage(
		ctx,
		conn,
		request,
	); err != nil {
		return newStreamFailure(
			streamFailureWrite,
			"write dynamic subscription operation",
			err,
		)
	}

	return nil
}

func (c *StreamClient) handleDynamicMessage(ctx context.Context, registry *streamRegistry, state *streamSubscriptionState, envelope streamEnvelope, onBook func(OutcomeEncoding, OrderBook) error) error {
	return c.handleDynamicMessageInterested(ctx, registry, state, envelope, func(e OutcomeEncoding, _ uint64, b OrderBook) error { return onBook(e, b) })
}
func (c *StreamClient) handleDynamicMessageInterested(
	ctx context.Context,
	registry *streamRegistry,
	state *streamSubscriptionState,
	envelope streamEnvelope,
	onBook func(OutcomeEncoding, uint64, OrderBook) error,
) error {
	switch envelope.Channel {
	case streamChannelAck:
		ack, err := decodeStreamAcknowledgement(envelope)
		if err != nil {
			return newStreamFailure(
				streamFailureProtocol,
				"decode dynamic acknowledgement",
				err,
			)
		}

		if entry := state.entries[ack.Subscription.Coin]; entry != nil {
			current := registry.interestGeneration(streamSubscriptionKey{Network: c.network, Encoding: entry.encoding})
			if current != 0 && current != entry.interestGeneration {
				return ErrStreamInterestChanged
			}
		} else if _, retired := state.retired[ack.Subscription.Coin]; retired {
			return nil
		}

		if err := state.acknowledge(
			ack,
			time.Now(),
		); err != nil {
			return newStreamFailure(
				streamFailureProtocol,
				"validate dynamic acknowledgement",
				err,
			)
		}

	case streamChannelL2Book:
		book, err := c.decodeStreamBookPayload(envelope)
		if err != nil {
			return newStreamFailure(
				streamFailureProtocol,
				"decode dynamic order book",
				err,
			)
		}

		encoding, deliver, err := state.route(book.Coin)
		if err != nil {
			return newStreamFailure(
				streamFailureProtocol,
				"route dynamic order book",
				err,
			)
		}

		if !deliver {
			return nil
		}

		key := streamSubscriptionKey{
			Network:  c.network,
			Encoding: encoding,
		}

		interest := state.entries[book.Coin].interestGeneration
		if registry.interestGeneration(key) != interest {
			return nil
		}

		if err := ctx.Err(); err != nil {
			return err
		}

		if err := onBook(encoding, interest, book); err != nil {
			return newStreamFailure(
				streamFailureConsumer,
				"deliver dynamic order book",
				err,
			)
		}

	case streamChannelError:
		return newStreamFailure(
			streamFailureUpstream,
			"dynamic stream",
			fmt.Errorf("upstream rejected stream operation"),
		)

	case streamChannelPong:
		return nil
	}

	return nil
}
