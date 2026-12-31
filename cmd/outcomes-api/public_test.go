package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicIsolation(t *testing.T) {
	t.Setenv("TESTNET_APPROVED", "true")
	h := publicReads(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/readyz", "", 204}, {"GET", "/api/markets/1/book/0/stream", "", 204}, {"POST", "/api/testnet/authorize", "{}", 405}, {"GET", "/api/testnet/session", "", 404}, {"GET", "/metrics", "", 404}, {"GET", "/api/markets/../testnet/session", "", 404}, {"GET", "/api/markets", "{}", 405}, {"GET", "/api/rpc", "", 404}, {"POST", "/api/research", "{}", 405},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
	}
}
