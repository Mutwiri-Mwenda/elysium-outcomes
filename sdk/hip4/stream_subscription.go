package hip4

import (
	"context"
	"fmt"
	"time"

	"github.com/coder/websocket"
)

// streamOrderBookOnce runs one streaming session
// with heartbeat support but without reconnection.
func (c *StreamClient) streamOrderBookOnce(
	ctx context.Context,
	encoding OutcomeEncoding,
	onBook func(OrderBook) error,
) error {
	return c.streamOrderBookSession(
		ctx,
		encoding,
		DefaultStreamHeartbeatInterval,
		onBook,
	)
}

func (c *StreamClient) streamOrderBookSession(
	ctx context.Context,
	encoding OutcomeEncoding,
	heartbeatInterval time.Duration,
	onBook func(OrderBook) error,
) error {
	if onBook == nil {
		return fmt.Errorf("order book handler is required")
	}

	if heartbeatInterval <= 0 {
		return fmt.Errorf("heartbeat interval must be positive")
	}

	request, err := encodeBookSubscription(
		streamMethodSubscribe,
		encoding,
	)
	if err != nil {
		return newStreamFailure(
			streamFailureProtocol,
			"encode subscription",
			err,
		)
	}

	sessionCtx, cancelSession := context.WithCancelCause(ctx)
	defer cancelSession(nil)

	releaseSubscription, err := c.admission.acquireSubscription(sessionCtx)
	if err != nil {
		return err
	}
	defer releaseSubscription()

	managed, err := c.connectAdmitted(sessionCtx)
	if err != nil {
		return err
	}
	defer managed.Close()

	conn := managed.conn

	err = c.writeStreamMessage(
		sessionCtx,
		conn,
		request,
	)

	if err != nil {
		return newStreamFailure(
			streamFailureWrite,
			"subscribe to order book",
			err,
		)
	}

	heartbeatDone := make(chan struct{})

	go func() {
		defer close(heartbeatDone)

		err := c.runHeartbeat(
			sessionCtx,
			conn,
			heartbeatInterval,
		)

		if err != nil {
			cancelSession(err)
		}
	}()

	defer func() {
		cancelSession(nil)
		<-heartbeatDone
	}()

	err = c.readStreamOrderBooks(
		sessionCtx,
		conn,
		encoding,
		onBook,
	)

	cancelSession(err)

	return context.Cause(sessionCtx)
}

func (c *StreamClient) readStreamOrderBooks(
	ctx context.Context,
	conn *websocket.Conn,
	encoding OutcomeEncoding,
	onBook func(OrderBook) error,
) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		readCtx, cancelRead := context.WithTimeout(
			ctx,
			c.readTimeout,
		)

		messageType, data, err := conn.Read(readCtx)
		cancelRead()

		if err != nil {
			return newStreamFailure(
				streamFailureRead,
				"read market stream",
				err,
			)
		}

		if messageType != websocket.MessageText {
			return newStreamFailure(
				streamFailureProtocol,
				"decode stream message",
				fmt.Errorf("unexpected stream message type"),
			)
		}

		envelope, err := decodeStreamEnvelope(data)
		if err != nil {
			return newStreamFailure(
				streamFailureProtocol,
				"decode stream envelope",
				err,
			)
		}

		switch envelope.Channel {
		case streamChannelAck:
			continue

		case streamChannelPong:
			continue

		case streamChannelError:
			return newStreamFailure(
				streamFailureUpstream,
				"upstream stream error",
				fmt.Errorf("upstream rejected stream operation"),
			)

		case streamChannelL2Book:
			book, err := c.decodeStreamOrderBook(
				envelope,
				encoding,
			)
			if err != nil {
				return newStreamFailure(
					streamFailureProtocol,
					"decode order book",
					err,
				)
			}

			if err := ctx.Err(); err != nil {
				return err
			}

			if err := onBook(book); err != nil {
				return newStreamFailure(
					streamFailureConsumer,
					"deliver order book",
					err,
				)
			}

		default:
			continue
		}
	}
}
