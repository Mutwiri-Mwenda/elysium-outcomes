package hip4

import (
	"errors"
	"fmt"
	"testing"
)

func TestStreamRouterMultipleMarkets(t *testing.T) {
	client, err := newTestStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	subscriptions := map[Coin]OutcomeEncoding{
		"#110741": 110741,
		"#110740": 110740,
		"#110751": 110751,
	}

	for coin, expected := range subscriptions {
		t.Run(string(coin), func(t *testing.T) {
			payload := fmt.Sprintf(
				`{"channel":"l2Book","data":{"coin":%q,"time":1797501956581,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`,
				coin,
			)

			envelope, err := decodeStreamEnvelope(
				[]byte(payload),
			)
			if err != nil {
				t.Fatal(err)
			}

			encoding, book, err :=
				client.routeStreamOrderBook(
					envelope,
					subscriptions,
				)
			if err != nil {
				t.Fatal(err)
			}

			if encoding != expected {
				t.Fatalf(
					"expected encoding %d, got %d",
					expected, encoding,
				)
			}

			if book.Coin != coin {
				t.Fatal("incorrect market routing")
			}

			if book.Network != Testnet {
				t.Fatal("incorrect network")
			}

			if len(book.Asks()) != 1 {
				t.Fatal("incorrect ask levels")
			}
		})
	}
}

func TestStreamRouterUnexpectedMarket(t *testing.T) {
	client, err := newTestStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	envelope, err := decodeStreamEnvelope([]byte(
		`{"channel":"l2Book","data":{"coin":"#110751","time":1797501956581,"levels":[[],[]]}}`,
	))
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = client.routeStreamOrderBook(
		envelope,
		map[Coin]OutcomeEncoding{
			"#110741": 110741,
		},
	)

	if !errors.Is(err, ErrStreamUnexpectedSubscription) {
		t.Fatalf("expected unexpected subscription, got %v", err)
	}
}

func TestStreamRouterInvalidMapping(t *testing.T) {
	client, err := newTestStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	envelope, err := decodeStreamEnvelope([]byte(
		`{"channel":"l2Book","data":{"coin":"#110741","time":1797501956581,"levels":[[],[]]}}`,
	))
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = client.routeStreamOrderBook(
		envelope,
		map[Coin]OutcomeEncoding{
			"#110741": 110740,
		},
	)

	if !errors.Is(err, ErrInvalidDomainModel) {
		t.Fatalf("expected invalid mapping, got %v", err)
	}
}

func TestStreamRouterMalformedPayload(t *testing.T) {
	client, err := newTestStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	envelope, err := decodeStreamEnvelope([]byte(
		`{"channel":"l2Book","data":{"coin":"#110741"}}`,
	))
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = client.routeStreamOrderBook(
		envelope,
		map[Coin]OutcomeEncoding{
			"#110741": 110741,
		},
	)

	if !errors.Is(err, ErrInvalidDomainModel) {
		t.Fatalf("expected invalid payload, got %v", err)
	}
}
