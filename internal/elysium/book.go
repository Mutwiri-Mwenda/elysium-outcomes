package elysium

import (
	"context"
	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

type Quote struct{ Bid, Ask h.Decimal }

func price(w words) (h.Decimal, error) {
	v, e := w.uints(64)
	if e != nil || v[0] == 0 || v[0] > 1e8 {
		return "", ErrMalformed
	}
	return decimal(v[0], 8), nil
}

func quote(w words) (Quote, error) {
	v, e := w.uints(64, 64)
	if e != nil || v[0] == 0 || v[1] > 1e8 || v[0] >= v[1] {
		return Quote{}, ErrMalformed
	}
	return Quote{decimal(v[0], 8), decimal(v[1], 8)}, nil
}

func (c *Client) SpotPx(ctx context.Context, enc h.OutcomeEncoding) (h.Decimal, Snapshot, error) {
	a, e := asset(enc)
	if e != nil {
		return "", Snapshot{}, e
	}
	s, r, e := c.latest(ctx, input(0x808, a))
	if e != nil {
		return "", s, e
	}
	p, e := price(r[0])
	return p, s, e
}

func (c *Client) BBO(ctx context.Context, enc h.OutcomeEncoding) (Quote, Snapshot, error) {
	a, e := asset(enc)
	if e != nil {
		return Quote{}, Snapshot{}, e
	}
	s, r, e := c.latest(ctx, input(0x80e, a))
	if e != nil {
		return Quote{}, s, e
	}
	q, e := quote(r[0])
	return q, s, e
}

type Book struct {
	Data h.OrderBook
	Spot h.Decimal
}

// L2Book accepts only complete two-sided previews within a single page per
// side. A larger or inconsistent snapshot needs a whole-provider fallback.
func (c *Client) L2Book(ctx context.Context, enc h.OutcomeEncoding) (Book, Snapshot, error) {
	a, e := asset(enc)
	if e != nil {
		return Book{}, Snapshot{}, e
	}
	s, r, e := c.latest(ctx, input(0x8f1, a), input(0x8f0, a, 0, 0), input(0x8f0, a, 1, 0), input(0x80e, a), input(0x808, a))
	if e != nil {
		return Book{}, s, e
	}
	b, e := decodeBook(enc, s, r)
	return b, s, e
}

func decodeBook(enc h.OutcomeEncoding, s Snapshot, r []words) (Book, error) {
	if len(r) != 5 {
		return Book{}, ErrMalformed
	}
	meta, e := r[0].uints(8, 8, 64, 64)
	if e != nil || meta[0] != 8 || meta[1] != 0 {
		return Book{}, ErrMalformed
	}
	coin, e := enc.Coin()
	if e != nil {
		return Book{}, e
	}
	b := h.OrderBook{Network: h.Testnet, Coin: coin, Time: s.TimeMS}
	for side, count := range meta[2:] {
		w := r[side+1]
		if count == 0 || count > 20 || len(w) != 32*(2+3*int(count)) {
			return Book{}, ErrMalformed
		}
		head, e := w[:64].uints(64, 64)
		if e != nil || head[0] != 32 || head[1] != count {
			return Book{}, ErrMalformed
		}
		var prev uint64
		for row := w[64:]; len(row) > 0; row = row[96:] {
			v, e := row[:96].uints(64, 64, 64)
			if e != nil || v[0] == 0 || v[0] > 1e8 || v[1] == 0 || v[2] == 0 || prev != 0 && (side == 0 && prev <= v[0] || side == 1 && prev >= v[0]) {
				return Book{}, ErrMalformed
			}
			prev = v[0]
			b.Levels[side] = append(b.Levels[side], h.BookLevel{Price: decimal(v[0], 8), Quantity: decimal(v[1], 0), OrderCount: v[2]})
		}
	}
	q, e := quote(r[3])
	if e != nil || q.Bid != b.Bids()[0].Price || q.Ask != b.Asks()[0].Price {
		return Book{}, ErrMalformed
	}
	p, e := price(r[4])
	if e != nil {
		return Book{}, e
	}
	return Book{b, p}, nil
}
