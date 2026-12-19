package main

import (
	"context"
	"encoding/json"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExactBookBoundary(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"coin":"#10","time":18446744073709551615,"levels":[[{"px":"0.100000000000000001","sz":"9007199254740993","n":18446744073709551615}],[{"px":"0.2","sz":"1","n":1}]]}`))
	}))
	defer upstream.Close()
	client, err := hip4.NewClient(hip4.Config{Network: hip4.Testnet, BaseURL: upstream.URL})
	if err != nil {
		t.Fatal(err)
	}
	a := api{clients: map[hip4.Network]*hip4.Client{hip4.Testnet: client}, fixture: true}
	r := httptest.NewRequest("GET", "/api/markets/1/book/0?network=testnet", nil).WithContext(context.Background())
	w := httptest.NewRecorder()
	a.serve(w, r)
	var envelope struct {
		Network    string `json:"network"`
		ObservedAt any    `json:"observedAt"`
		Provenance struct {
			Provider       string `json:"provider"`
			Kind           string `json:"kind"`
			FallbackReason string `json:"fallbackReason"`
		} `json:"provenance"`
		Data struct {
			Time string `json:"time"`
			Bids []struct {
				Orders   string `json:"orders"`
				Quantity string `json:"quantity"`
			} `json:"bids"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Provenance.Provider != "hyperliquid" || envelope.Provenance.Kind != "historical_fixture" || envelope.Provenance.FallbackReason == "" {
		t.Fatal("incorrect fallback provenance", w.Body.String())
	}
	if w.Code != 200 || envelope.Network != "testnet" || envelope.ObservedAt != nil || envelope.Data.Time != "18446744073709551615" || envelope.Data.Bids[0].Quantity != "9007199254740993" || envelope.Data.Bids[0].Orders != "18446744073709551615" {
		t.Fatal(w.Body.String())
	}
}
