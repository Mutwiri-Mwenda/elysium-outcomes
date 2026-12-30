package hip4

import "errors"

// ErrStreamUnexpectedSubscription rejects data outside the physical subscription set.
var ErrStreamUnexpectedSubscription = errors.New(
	"received data for an unexpected subscription",
)

// routeStreamOrderBook validates and routes a snapshot
// against the current session's permitted subscriptions.
//
// The session owns the subscriptions map. It must not
// be mutated concurrently with this operation.
func (c *StreamClient) routeStreamOrderBook(
	envelope streamEnvelope,
	subscriptions map[Coin]OutcomeEncoding,
) (OutcomeEncoding, OrderBook, error) {
	book, err := c.decodeStreamBookPayload(envelope)
	if err != nil {
		return 0, OrderBook{}, err
	}

	encoding, exists := subscriptions[book.Coin]
	if !exists {
		return 0, OrderBook{},
			ErrStreamUnexpectedSubscription
	}

	expectedCoin, err := encoding.Coin()
	if err != nil {
		return 0, OrderBook{}, err
	}

	if expectedCoin != book.Coin {
		return 0, OrderBook{}, modelError(
			"data.coin",
			"subscription mapping mismatch",
		)
	}

	return encoding, book, nil
}
