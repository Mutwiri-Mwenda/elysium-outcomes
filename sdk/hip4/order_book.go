package hip4

import (
	"context"
	"encoding/json"
)

// BookLevel is one reported price level, with exact price and base quantity.
type BookLevel struct {
	// Price is exact native price text.
	Price Decimal `json:"px"`
	// Quantity is exact native base quantity text.
	Quantity Decimal `json:"sz"`
	// OrderCount retains the unsigned reported order count.
	OrderCount uint64 `json:"n"`
}

// UnmarshalJSON decodes the BookLevel wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (l *BookLevel) UnmarshalJSON(data []byte) error {
	var next BookLevel
	if err := decodeDomainObject(data, requiredField("px", &next.Price),
		requiredField("sz", &next.Quantity), requiredField("n", &next.OrderCount)); err != nil {
		return err
	}
	*l = next
	return nil
}

// OrderBook is a reported snapshot for a single outcome side. Levels contains
// bids followed by asks, each retained in wire order. Time is the wire timestamp.
type OrderBook struct {
	// Network is the configured source network attached by the client.
	Network Network `json:"-"`
	// Coin is the requested outcome spot coin, checked against the response.
	Coin Coin `json:"coin"`
	// Time retains the unsigned native wire timestamp without floating-point conversion.
	Time uint64 `json:"time"`
	// Levels contains bids at index zero and asks at index one, each in wire order.
	Levels [2][]BookLevel `json:"levels"`
}

// UnmarshalJSON decodes the OrderBook wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (b *OrderBook) UnmarshalJSON(data []byte) error {
	var next OrderBook
	var levels json.RawMessage
	if err := decodeDomainObject(data, requiredField("coin", &next.Coin),
		requiredField("time", &next.Time), requiredField("levels", &levels)); err != nil {
		return err
	}
	if _, _, err := DecodeOutcomeCoin(next.Coin); err != nil {
		return modelError("coin", "expected outcome coin")
	}
	if err := decodeDomainPair(levels, &next.Levels[0], &next.Levels[1]); err != nil {
		return modelAt("levels", err)
	}
	*b = next
	return nil
}

// Bids returns the bid slice in wire order; it shares storage with Levels.
func (b OrderBook) Bids() []BookLevel { return b.Levels[0] }

// Asks returns the ask slice in wire order; it shares storage with Levels.
func (b OrderBook) Asks() []BookLevel { return b.Levels[1] }

// OutcomeOrderBook retrieves a single side's book. A null body represents an
// unavailable snapshot and returns nil, nil. An empty book has two empty arrays.
func (c *Client) OutcomeOrderBook(ctx context.Context, encoding OutcomeEncoding) (*OrderBook, error) {
	coin, err := encoding.Coin()
	if err != nil {
		return nil, err
	}
	payload := struct {
		Type string `json:"type"`
		Coin Coin   `json:"coin"`
	}{Type: OperationL2Book, Coin: coin}
	book, err := executeReadInfo[OrderBook](ctx, c, OperationL2Book, payload, true)
	if err != nil || book == nil {
		return nil, err
	}
	if book.Coin != coin {
		return nil, &DecodeError{Operation: OperationL2Book, Cause: modelError("coin", "does not match requested coin")}
	}
	book.Network = c.network
	return book, nil
}
