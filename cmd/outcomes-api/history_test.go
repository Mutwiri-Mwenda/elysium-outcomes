package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestHistoryAPIValidationAndEmpty(t *testing.T) {
	for _, path := range []string{"/api/markets/1/book/0/history?range=100y", "/api/markets/01/book/0/history", "/api/markets/1/book/2/history", "/api/markets/1/book/0/history?network=bad", "/api/markets/1/book/0/history?start=0&end=9999999999999", "/api/markets/1/book/0/history?interval=1", "/api/markets/1/book/0/history?range=1h&range=1d", "/api/markets/1/book/0/history?owner=secret"} {
		w := httptest.NewRecorder()
		api{}.serveHistory(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 400 {
			t.Fatalf("invalid history query accepted %s: %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	api{fixture: true}.serveHistory(w, httptest.NewRequest("GET", "/api/markets/1/book/0/history?network=testnet&range=30d", nil))
	var response map[string]any
	if json.Unmarshal(w.Body.Bytes(), &response) != nil || w.Code != 200 || response["kind"] != "historical_fixture" || len(response["points"].([]any)) != 0 {
		t.Fatal(w.Body.String())
	}
}
func TestHistoryUsesExistingGETAdmission(t *testing.T) {
	app := newApplication(api{fixture: true})
	defer app.stopWorkers()
	for _, method := range []string{"POST", "DELETE"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(method, "/api/markets/1/book/0/history", nil).WithContext(context.Background()))
		if w.Code != 405 {
			t.Fatal("history write admitted")
		}
	}
}
