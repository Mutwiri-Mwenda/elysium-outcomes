package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func marketFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "experiments", "hip4", name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func marketReadClient(t *testing.T, network Network, operation, key string, value any, body []byte) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]json.RawMessage
		expected, _ := json.Marshal(value)
		if r.Method != http.MethodPost || r.URL.Path != "/info" ||
			json.NewDecoder(r.Body).Decode(&request) != nil ||
			string(request["type"]) != fmt.Sprintf("%q", operation) ||
			string(request[key]) != string(expected) || len(request) != 2 {
			t.Error("unexpected market data request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	config := Config{Network: network, BaseURL: server.URL}
	if operation == OperationUserRole {
		policy := DefaultRateLimitConfig()
		policy.WeightPerMinute = 940
		policy.BurstWeight = 60
		limiter, err := NewRateLimiter(policy)
		if err != nil {
			t.Fatal(err)
		}
		config.RateLimiter = limiter
	}
	client, err := NewClient(config)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestOutcomeOrderBook(t *testing.T) {
	for _, coin := range []Coin{"#629580", "#629581"} {
		client := marketReadClient(t, Mainnet, OperationL2Book, "coin", coin,
			marketFixture(t, "orderbook-"+string(coin[1:])+".json"))
		id, side, _ := DecodeOutcomeCoin(coin)
		encoding, _ := EncodeOutcome(id, side)
		book, err := client.OutcomeOrderBook(context.Background(), encoding)
		if err != nil || book.Coin != coin || book.Network != Mainnet ||
			len(book.Bids()) == 0 || len(book.Asks()) == 0 || book.Time == 0 {
			t.Fatalf("book = %+v, err = %v", book, err)
		}
	}
	client := marketReadClient(t, Mainnet, OperationL2Book, "coin", "#629580", marketFixture(t, "orderbook-invalid-side.json"))
	if book, err := client.OutcomeOrderBook(context.Background(), 629580); book != nil || err != nil {
		t.Fatalf("null book = %+v, err = %v", book, err)
	}
	if _, err := client.OutcomeOrderBook(context.Background(), 629582); !errors.Is(err, ErrInvalidOutcomeSide) {
		t.Fatalf("invalid side error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.OutcomeOrderBook(ctx, 629580); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled read error = %v", err)
	}
}

func TestOrderBookValidation(t *testing.T) {
	for _, levels := range []string{`[[]]`, `[null,[]]`, `[[null],[]]`, `[[{"px":"1","sz":"2"}],[]]`, `[[{"px":1,"sz":"2","n":1}],[]]`} {
		var book OrderBook
		body := fmt.Sprintf(`{"coin":"#10","time":0,"levels":%s}`, levels)
		if err := json.Unmarshal([]byte(body), &book); !errors.Is(err, ErrInvalidDomainModel) {
			t.Errorf("%s: %v", body, err)
		}
	}
	body := []byte(`{"coin":"#10","time":0,"levels":[[{"px":"0.00100","sz":"99999999999999999999999.000","n":0}],[]]}`)
	client := marketReadClient(t, Testnet, OperationL2Book, "coin", "#10", body)
	book, err := client.OutcomeOrderBook(context.Background(), 10)
	if err != nil || book.Bids()[0] != (BookLevel{"0.00100", "99999999999999999999999.000", 0}) || book.Asks() == nil || len(book.Asks()) != 0 {
		t.Fatalf("book = %+v, err = %v", book, err)
	}
	client = marketReadClient(t, Testnet, OperationL2Book, "coin", "#11", body)
	var decode *DecodeError
	if _, err := client.OutcomeOrderBook(context.Background(), 11); !errors.As(err, &decode) {
		t.Fatalf("mismatched coin error = %v", err)
	}
}

func FuzzOrderBook(f *testing.F) {
	f.Add([]byte(`{"coin":"#10","time":0,"levels":[[],[]]}`))
	f.Add([]byte(`{"coin":"#10","time":0,"levels":[null,[]]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		var book OrderBook
		if json.Unmarshal(data, &book) != nil {
			return
		}
		encoded, err := json.Marshal(book)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(encoded, &book); err != nil {
			t.Fatal(err)
		}
	})
}
