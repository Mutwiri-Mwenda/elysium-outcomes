package hip4

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestOutcomeTradeFixtures(t *testing.T) {
	var trades []OutcomeTrade
	if err := json.Unmarshal(marketFixture(t, "trades-14911.json"), &trades); err != nil {
		t.Fatal(err)
	}
	hashes := make(map[string]bool)
	var repeated bool
	for _, trade := range trades {
		users, ok := trade.Users.Get()
		if trade.Coin != "#14911" || !ok || len(users) != 2 || trade.Time == 0 {
			t.Fatalf("unexpected trade %+v", trade)
		}
		repeated = repeated || hashes[trade.Hash]
		hashes[trade.Hash] = true
	}
	if !repeated || trades[0].Price != "0.89426" || trades[0].Quantity != "142.0" {
		t.Fatal("fixture values lost")
	}
	if err := json.Unmarshal(marketFixture(t, "trades-629580.json"), &trades); err != nil || trades == nil || len(trades) != 0 {
		t.Fatalf("empty trades = %+v, err = %v", trades, err)
	}
}

func TestOutcomeTradeWireValues(t *testing.T) {
	var trade OutcomeTrade
	err := json.Unmarshal([]byte(`{"coin":"#10","side":"future","px":"0.100","sz":"2.000","time":18446744073709551615,"hash":"opaque","tid":18446744073709551615,"users":null}`), &trade)
	if err != nil || trade.ID != ^uint64(0) || trade.Time != ^uint64(0) ||
		trade.Side != "future" || trade.Price != "0.100" || trade.Quantity != "2.000" || !trade.Users.IsNull() {
		t.Fatalf("trade = %+v, err = %v", trade, err)
	}
	if _, err := FixedEndpointWeight(OperationRecentTrades); !errors.Is(err, ErrDynamicEndpointWeight) {
		t.Fatalf("recentTrades weight error = %v", err)
	}
}
