package hip4

import (
	"context"
	"fmt"
	"net/http"

	"github.com/coder/websocket"
)

// connect establishes a single WebSocket connection.
// The caller owns the connection and must close it.
func (c *StreamClient) connect(
	ctx context.Context,
) (*websocket.Conn, error) {
	dialCtx, cancel := context.WithTimeout(
		ctx,
		c.connectTimeout,
	)
	defer cancel()

	httpClient := &http.Client{
		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			return http.ErrUseLastResponse
		},
	}

	conn, _, err := websocket.Dial(
		dialCtx,
		c.endpoint,
		&websocket.DialOptions{
			HTTPClient:      httpClient,
			CompressionMode: websocket.CompressionDisabled,
		},
	)

	if err != nil {
		return nil, newStreamFailure(
			streamFailureConnect,
			fmt.Sprintf("connect to %s market stream", c.network),
			err,
		)
	}

	conn.SetReadLimit(c.maxMessageSize)

	return conn, nil
}
