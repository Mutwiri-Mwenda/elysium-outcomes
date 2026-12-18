package hip4

import "encoding/json"

// decodeStreamBookPayload validates a native order book
// snapshot without assuming a particular subscription.
func (c *StreamClient) decodeStreamBookPayload(
	envelope streamEnvelope,
) (OrderBook, error) {
	if envelope.Channel != streamChannelL2Book {
		return OrderBook{}, modelError(
			"channel",
			"expected l2Book channel",
		)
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

	book.Network = c.network

	return book, nil
}

// decodeStreamOrderBook retains the single-market
// subscription validation used by existing sessions.
func (c *StreamClient) decodeStreamOrderBook(
	envelope streamEnvelope,
	encoding OutcomeEncoding,
) (OrderBook, error) {
	coin, err := encoding.Coin()
	if err != nil {
		return OrderBook{}, err
	}

	book, err := c.decodeStreamBookPayload(envelope)
	if err != nil {
		return OrderBook{}, err
	}

	if book.Coin != coin {
		return OrderBook{}, modelError(
			"data.coin",
			"does not match subscribed coin",
		)
	}

	return book, nil
}
