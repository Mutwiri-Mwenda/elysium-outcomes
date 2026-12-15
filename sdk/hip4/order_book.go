package hip4

import (
	"context"
	"encoding/json"
)

// BookLevel is one reported price level, with exact price and base quantity.
type BookLevel struct {
	Price      Decimal `json:"px"`
	Quantity   Decimal `json:"sz"`
	OrderCount uint64  `json:"n"`
}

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
	Network Network        `json:"-"`
	Coin    Coin           `json:"coin"`
	Time    uint64         `json:"time"`
	Levels  [2][]BookLevel `json:"levels"`
}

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

func (b OrderBook) Bids() []BookLevel { return b.Levels[0] }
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
