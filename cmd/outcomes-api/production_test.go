package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

func TestProductionReadOnly(t *testing.T) {
	app := newApplication(api{
		clients: map[hip4.Network]*hip4.Client{
			hip4.Mainnet: nil,
			hip4.Testnet: nil,
		},
	})
	defer app.stopWorkers()

	tests := []struct {
		method string
		path   string
		want   int
	}{
		{"GET", "/healthz", 200},
		{"GET", "/readyz", 200},
		{"GET", "/api/status", 200},
		{"GET", "/api/testnet/session", 404},
		{"GET", "/api/testnet/preflight", 404},
		{"POST", "/api/testnet/prepare", 405},
		{"POST", "/api/testnet/authorize", 405},
		{"POST", "/api/testnet/submit", 405},
		{"POST", "/api/testnet/cancel", 405},
		{"POST", "/api/testnet/prepare-cancel", 405},
		{"POST", "/api/testnet/reconcile", 405},
		{"POST", "/api/markets", 405},
		{"PUT", "/api/markets", 405},
		{"DELETE", "/api/markets", 405},
		{"PATCH", "/api/markets", 405},
	}

	for _, tt := range tests {
		t.Run(tt.method+"_"+tt.path, func(t *testing.T) {
			req := httptest.NewRequest(
				tt.method, tt.path, nil,
			)
			rec := httptest.NewRecorder()

			app.ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Fatalf(
					"expected %d, got %d: %s",
					tt.want,
					rec.Code,
					rec.Body.String(),
				)
			}

			if tt.want == 405 &&
				rec.Header().Get("Allow") != http.MethodGet {
				t.Fatal("expected GET-only policy")
			}
		})
	}
}
