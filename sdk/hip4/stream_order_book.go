package hip4

import (
	"encoding/json"
)

// decodeStreamOrderBook validates a reported order book
// against the expected network and subscribed outcome.
func (c *StreamClient) decodeStreamOrderBook(
	envelope streamEnvelope,
	encoding OutcomeEncoding,
) (OrderBook, error) {
	if envelope.Channel != streamChannelL2Book {
		return OrderBook{}, modelError(
			"channel",
			"expected l2Book channel",
		)
	}

	coin, err := encoding.Coin()
	if err != nil {
		return OrderBook{}, err
	}

	if len(envelope.Data) == 0 ||
		isJSONNull(envelope.Data) {
		return OrderBook{}, modelError(
			"data",
			"order book payload is required",
		)
	}

	var book OrderBook

	if err := json.Unmarshal(
		envelope.Data,
		&book,
	); err != nil {
		return OrderBook{}, modelAt("data", err)
	}

	if book.Coin != coin {
		return OrderBook{}, modelError(
			"data.coin",
			"does not match subscribed coin",
		)
	}

	book.Network = c.network

	return book, nil
}
