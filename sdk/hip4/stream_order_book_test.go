package hip4

import (
	"errors"
	"testing"
)

func TestDecodeStreamOrderBook(t *testing.T) {
	client, err := NewStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	message := []byte(`{
		"channel":"l2Book",
		"data":{
			"coin":"#110741",
			"time":1797501956581,
			"levels":[
				[],
				[{"px":"0.47","sz":"82.0","n":1}]
			]
		}
	}`)

	envelope, err := decodeStreamEnvelope(message)
	if err != nil {
		t.Fatal(err)
	}

	book, err := client.decodeStreamOrderBook(
		envelope,
		OutcomeEncoding(110741),
	)
	if err != nil {
		t.Fatal(err)
	}

	if book.Network != Testnet {
		t.Fatal("incorrect network")
	}

	if book.Coin != Coin("#110741") {
		t.Fatal("incorrect coin")
	}

	if book.Time != 1797501956581 {
		t.Fatal("incorrect timestamp")
	}

	if len(book.Bids()) != 0 {
		t.Fatal("expected empty bid side")
	}

	if len(book.Asks()) != 1 {
		t.Fatal("expected one ask level")
	}

	ask, err := book.BestAsk()
	if err != nil {
		t.Fatal(err)
	}

	if ask.Price != Decimal("0.47") ||
		ask.Quantity != Decimal("82.0") ||
		ask.OrderCount != 1 {
		t.Fatal("incorrect ask level")
	}

	if _, err := book.BestBid(); !errors.Is(
		err, ErrEmptyBookSide,
	) {
		t.Fatal("expected empty bid side error")
	}

	if _, err := book.Midpoint(); !errors.Is(
		err, ErrEmptyBookSide,
	) {
		t.Fatal("expected unavailable midpoint")
	}
}

func TestDecodeStreamOrderBookInvalid(t *testing.T) {
	client, err := NewStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		input string
	}{
		{
			"wrong channel",
			`{"channel":"pong"}`,
		},
		{
			"missing payload",
			`{"channel":"l2Book"}`,
		},
		{
			"null payload",
			`{"channel":"l2Book","data":null}`,
		},
		{
			"wrong coin",
			`{"channel":"l2Book","data":{
				"coin":"#110740",
				"time":1797501956581,
				"levels":[[],[]]
			}}`,
		},
		{
			"invalid coin",
			`{"channel":"l2Book","data":{
				"coin":"BTC",
				"time":1797501956581,
				"levels":[[],[]]
			}}`,
		},
		{
			"missing timestamp",
			`{"channel":"l2Book","data":{
				"coin":"#110741",
				"levels":[[],[]]
			}}`,
		},
		{
			"invalid price type",
			`{"channel":"l2Book","data":{
				"coin":"#110741",
				"time":1797501956581,
				"levels":[[],[
					{"px":0.47,"sz":"82.0","n":1}
				]]
			}}`,
		},
		{
			"invalid levels",
			`{"channel":"l2Book","data":{
				"coin":"#110741",
				"time":1797501956581,
				"levels":[[]]
			}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			envelope, err := decodeStreamEnvelope(
				[]byte(tt.input),
			)
			if err != nil {
				t.Fatal(err)
			}

			_, err = client.decodeStreamOrderBook(
				envelope,
				OutcomeEncoding(110741),
			)

			if !errors.Is(err, ErrInvalidDomainModel) {
				t.Fatalf(
					"expected domain error, got %v",
					err,
				)
			}
		})
	}
}
