package hip4

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestPerpCandleScope(t *testing.T) {
	row := `{"t":1797681600000,"T":1797695999999,"s":"BTC","i":"4h","o":"47203.0","c":"47259.0","h":"47345.0","l":"47018.0","v":"2291.34746","n":25131}`
	var c PerpCandle
	if e := json.Unmarshal([]byte(row), &c); e != nil || c.Close != "47259.0" {
		t.Fatal(c, e)
	}
	var outcome OutcomeCandle
	if json.Unmarshal([]byte(row), &outcome) == nil {
		t.Fatal("relaxed outcome price bound")
	}
	for _, pair := range [][2]string{{"BTC", "#10"}, {"BTC", "WBTC"}, {"4h", "6h"}, {"1797681600000", "1797681600001"}, {"1797695999999", "1797695999998"}, {"47345.0", "47019.0"}, {"47018.0", "48000.0"}, {"2291.34746", "-1"}, {`"i":"4h"`, `"i":"4h","i":"4h"`}} {
		if json.Unmarshal([]byte(strings.Replace(row, pair[0], pair[1], 1)), &c) == nil {
			t.Fatal(pair)
		}
	}
	client, e := NewClient(Config{Network: Testnet})
	if e != nil {
		t.Fatal(e)
	}
	defer client.CloseIdleConnections()
	if _, e := client.PerpCandles(context.Background(), "BTC", "4h", 1797681600000, 1797695999999); e == nil {
		t.Fatal("testnet accepted")
	}
	for _, s := range perpSymbols {
		for _, i := range []string{"1m", "5m", "15m", "30m", "1h", "4h", "12h", "1d"} {
			if PerpIntervalMillis(s, i) == 0 {
				t.Fatal(s, i)
			}
		}
	}
}
