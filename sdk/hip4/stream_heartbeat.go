package hip4

import (
	"context"
	"fmt"
	"time"

	"github.com/coder/websocket"
)

// DefaultStreamHeartbeatInterval paces application heartbeat writes.
const DefaultStreamHeartbeatInterval = 20 * time.Second

// runHeartbeat sends periodic application-level
// heartbeat messages until cancellation or failure.
func (c *StreamClient) runHeartbeat(
	ctx context.Context,
	conn *websocket.Conn,
	interval time.Duration,
) error {
	if interval <= 0 {
		return fmt.Errorf("heartbeat interval must be positive")
	}

	if conn == nil {
		return fmt.Errorf("heartbeat connection is required")
	}

	message, err := encodeStreamHeartbeat()
	if err != nil {
		return err
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case <-ticker.C:
			if err := ctx.Err(); err != nil {
				return err
			}

			err := c.writeStreamMessage(
				ctx,
				conn,
				message,
			)

			if err != nil {
				return newStreamFailure(
					streamFailureWrite,
					"write stream heartbeat",
					err,
				)
			}
		}
	}
}
