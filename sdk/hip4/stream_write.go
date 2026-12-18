package hip4

import (
	"context"

	"github.com/coder/websocket"
)

// writeStreamMessage admits an outgoing application
// message before attempting the physical write.
func (c *StreamClient) writeStreamMessage(
	ctx context.Context,
	conn *websocket.Conn,
	message []byte,
) error {
	if err := c.admission.admitMessage(ctx); err != nil {
		return err
	}

	writeCtx, cancel := context.WithTimeout(
		ctx,
		c.writeTimeout,
	)
	defer cancel()

	return conn.Write(
		writeCtx,
		websocket.MessageText,
		message,
	)
}
