package hip4

import "errors"

var (
	// ErrEmptyBookSide identifies a top-price calculation without the required side.
	ErrEmptyBookSide = errors.New("order book side is empty")
	// ErrCrossedBook identifies the retained compatibility sentinel for crossed books; current spread calculations preserve their signed result.
	ErrCrossedBook = errors.New("best bid exceeds best ask")
	// ErrInvalidBookSide identifies a depth request with an unsupported side selector.
	ErrInvalidBookSide = errors.New("invalid order book side")
)

// BookSide selects one side of a single reported order book.
type BookSide uint8

const (
	// BookBid selects bid-side depth.
	BookBid BookSide = iota
	// BookAsk selects ask-side depth.
	BookAsk
)

// BookDepth contains the base quantity and price-times-quantity sum across
// all reported levels on one side of a snapshot.
type BookDepth struct {
	// Quantity is the exact sum of base quantities on one side.
	Quantity Decimal
	// Notional is the exact sum of price times quantity on the same side.
	Notional Decimal
}

func bestLevel(levels []BookLevel, direction int) (BookLevel, error) {
	if len(levels) == 0 {
		return BookLevel{}, ErrEmptyBookSide
	}
	best := levels[0]
	if err := best.Price.Validate(); err != nil {
		return BookLevel{}, err
	}
	for _, level := range levels[1:] {
		order, err := level.Price.Cmp(best.Price)
		if err != nil {
			return BookLevel{}, err
		}
		if order == direction {
			best = level
		}
	}
	return best, nil
}

// BestBid returns the highest reported bid, retaining the first level at a tie.
func (b OrderBook) BestBid() (BookLevel, error) { return bestLevel(b.Bids(), 1) }

// BestAsk returns the lowest reported ask, retaining the first level at a tie.
func (b OrderBook) BestAsk() (BookLevel, error) { return bestLevel(b.Asks(), -1) }

func (b OrderBook) topPrices() (bid, ask Decimal, err error) {
	bestBid, err := b.BestBid()
	if err != nil {
		return "", "", err
	}
	bestAsk, err := b.BestAsk()
	if err != nil {
		return "", "", err
	}
	return bestBid.Price, bestAsk.Price, nil
}

func midpoint(bid, ask Decimal) (Decimal, error) {
	sum, err := bid.Add(ask)
	if err != nil {
		return "", err
	}
	return sum.Mul("0.5")
}

// Midpoint returns the exact arithmetic mean of the best bid and ask.
func (b OrderBook) Midpoint() (Decimal, error) {
	bid, ask, err := b.topPrices()
	if err != nil {
		return "", err
	}
	return midpoint(bid, ask)
}

// AbsoluteSpread returns best ask minus best bid, in price units.
func (b OrderBook) AbsoluteSpread() (Decimal, error) {
	bid, ask, err := b.topPrices()
	if err != nil {
		return "", err
	}
	return ask.Sub(bid)
}

// RelativeSpread returns the unitless ratio (ask - bid) / midpoint.
func (b OrderBook) RelativeSpread(scale int, mode RoundingMode) (Decimal, error) {
	bid, ask, err := b.topPrices()
	if err != nil {
		return "", err
	}
	spread, err := ask.Sub(bid)
	if err != nil {
		return "", err
	}
	mid, err := midpoint(bid, ask)
	if err != nil {
		return "", err
	}
	return spread.Quo(mid, scale, mode)
}

// Depth sums one side of the supplied snapshot. An empty side has zero depth.
func (b OrderBook) Depth(side BookSide) (BookDepth, error) {
	if side > BookAsk {
		return BookDepth{}, ErrInvalidBookSide
	}
	depth := BookDepth{Quantity: "0", Notional: "0"}
	for _, level := range b.Levels[side] {
		notional, err := level.Price.Mul(level.Quantity)
		if err != nil {
			return BookDepth{}, err
		}
		depth.Quantity, err = depth.Quantity.Add(level.Quantity)
		if err != nil {
			return BookDepth{}, err
		}
		depth.Notional, err = depth.Notional.Add(notional)
		if err != nil {
			return BookDepth{}, err
		}
	}
	return depth, nil
}

// Notional multiplies a supplied trade's price and base quantity exactly.
func (t OutcomeTrade) Notional() (Decimal, error) { return t.Price.Mul(t.Quantity) }

// TotalLessHold returns the arithmetic difference of the two reported fields.
// Account-specific trading and withdrawal availability can differ.
func (b SpotBalance) TotalLessHold() (Decimal, error) { return b.Total.Sub(b.Hold) }

// Complement returns the exact complementary settlement fraction.
func (f SettlementFraction) Complement() (SettlementFraction, error) {
	if err := f.Validate(); err != nil {
		return "", err
	}
	complement, err := Decimal("1").Sub(Decimal(f))
	return SettlementFraction(complement), err
}
