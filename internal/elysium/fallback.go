package elysium

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,256}$`)

// NewFromEnv is for server processes only. Never accept a caller-supplied host.
func NewFromEnv(n hip4.Network) (*Client, error) {
	c, err := New(n)
	if err != nil {
		return nil, err
	}
	key := os.Getenv("ELYSIUM_ALCHEMY_API_KEY")
	if key == "" {
		return c, nil
	}
	if !keyPattern.MatchString(key) {
		return nil, errors.New("invalid ELYSIUM_ALCHEMY_API_KEY")
	}
	backup, err := New(n)
	if err != nil {
		return nil, err
	}
	backup.network.URL = fmt.Sprintf("https://elysium-%s.g.alchemy.com", n)
	backup.provider = "alchemy"
	backup.endpoint = func() string { return backup.network.URL + "/v2/" + key }
	c.fallback = backup
	return c, nil
}

func transient(err error) bool {
	var status *HTTPError
	if errors.As(err, &status) {
		return status.Status == 429 || status.Status >= 500 && status.Status <= 599
	}
	var transport *TransportError
	return errors.As(err, &transport)
}

// Keep composite observations on one provider. Each constituent read, including
// each fallback read, still acquires shared admission and checks the chain.
func (c *Client) withProvider(ctx context.Context, run func(context.Context, *Client) error) (string, error) {
	if c.fallback == nil {
		return c.provider, run(ctx, c)
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	primary, stop := context.WithTimeout(ctx, time.Until(deadline)/2)
	err := run(primary, c)
	stop()
	if err == nil || ctx.Err() != nil || !transient(err) {
		return c.provider, err
	}
	err = run(ctx, c.fallback)
	return c.fallback.provider, redactFallback(err)
}

// Provider errors can echo the credential-bearing URL in any free-text field.
func redactFallback(err error) error {
	var status *HTTPError
	var rpc *RPCError
	switch {
	case err == nil, err == ErrMalformed, err == ErrNetwork, err == ErrAdmission, err == ErrUnsupported:
		return err
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.As(err, &status):
		return &HTTPError{Status: status.Status}
	case errors.As(err, &rpc):
		return &RPCError{Code: rpc.Code, Message: "Alchemy RPC failed"}
	default:
		return &TransportError{errors.New("Alchemy request failed")}
	}
}
