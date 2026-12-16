package hip4

import (
	"errors"
	"testing"
)

func TestMarketArithmetic(t *testing.T) {
	book := OrderBook{Levels: [2][]BookLevel{
		{{Price: "0.1", Quantity: "20"}, {Price: "0.200", Quantity: "2.5"}},
		{{Price: "0.80", Quantity: "5"}, {Price: "0.25", Quantity: "3"}},
	}}
	if bid, err := book.BestBid(); err != nil || bid.Price != "0.200" {
		t.Fatalf("bid = %+v, %v", bid, err)
	}
	if ask, err := book.BestAsk(); err != nil || ask.Price != "0.25" {
		t.Fatalf("ask = %+v, %v", ask, err)
	}
	if got, err := book.Midpoint(); err != nil || got != "0.225" {
		t.Fatalf("midpoint = %q, %v", got, err)
	}
	if got, err := book.AbsoluteSpread(); err != nil || got != "0.05" {
		t.Fatalf("spread = %q, %v", got, err)
	}
	if got, err := book.RelativeSpread(5, RoundHalfEven); err != nil || got != "0.22222" {
		t.Fatalf("relative spread = %q, %v", got, err)
	}
	if got, err := book.Depth(BookBid); err != nil || got != (BookDepth{"22.5", "2.5"}) {
		t.Fatalf("depth = %+v, %v", got, err)
	}
	if got, err := book.Depth(BookAsk); err != nil || got != (BookDepth{"8", "4.75"}) {
		t.Fatalf("ask depth = %+v, %v", got, err)
	}
	if got, err := (SettlementFraction("0.00001")).Complement(); err != nil || got != "0.99999" {
		t.Fatalf("complement = %q, %v", got, err)
	}
	if _, err := (SettlementFraction("1.01")).Complement(); !errors.Is(err, ErrInvalidDomainModel) {
		t.Fatalf("invalid fraction = %v", err)
	}
	if got, err := (SpotBalance{Total: "0", Hold: "0.10"}).TotalLessHold(); err != nil || got != "-0.1" {
		t.Fatalf("reported balance difference = %q, %v", got, err)
	}
}

func TestOrderBookArithmeticUnavailable(t *testing.T) {
	var book OrderBook
	if _, err := book.Midpoint(); !errors.Is(err, ErrEmptyBookSide) {
		t.Fatalf("empty book error = %v", err)
	}
	if depth, err := book.Depth(BookAsk); err != nil || depth != (BookDepth{"0", "0"}) {
		t.Fatalf("empty depth = %+v, %v", depth, err)
	}
	if _, err := book.Depth(2); !errors.Is(err, ErrInvalidBookSide) {
		t.Fatalf("bad side error = %v", err)
	}
	book.Levels = [2][]BookLevel{{{Price: "0.9"}}, {{Price: "0.8"}}}
	if spread, err := book.AbsoluteSpread(); err != nil || spread != "-0.1" {
		t.Fatalf("crossed book error = %v", err)
	}
	book.Levels = [2][]BookLevel{{{Price: "0"}}, {{Price: "-0.0"}}}
	if _, err := book.RelativeSpread(4, RoundHalfEven); !errors.Is(err, ErrDivisionByZero) {
		t.Fatalf("zero midpoint error = %v", err)
	}
}
