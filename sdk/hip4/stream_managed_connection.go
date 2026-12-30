package hip4

import (
	"context"
	"sync"

	"github.com/coder/websocket"
)

// managedStreamConnection owns a physical WebSocket
// connection and its admission permit.
type managedStreamConnection struct {
	conn    *websocket.Conn
	release func()
	once    sync.Once
}

func (c *managedStreamConnection) Close() {
	c.once.Do(func() {
		defer c.release()
		_ = c.conn.CloseNow()
	})
}

func (c *StreamClient) connectAdmitted(
	ctx context.Context,
) (*managedStreamConnection, error) {
	release, err := c.admission.acquireConnection(ctx)
	if err != nil {
		return nil, err
	}

	conn, err := c.connect(ctx)
	if err != nil {
		release()
		return nil, err
	}

	return &managedStreamConnection{
		conn:    conn,
		release: release,
	}, nil
}
