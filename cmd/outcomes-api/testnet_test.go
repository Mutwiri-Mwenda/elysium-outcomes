package main

import (
	"context"
	"encoding/json"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/execution"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/hyperliquid"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

type closedTestnetSource struct{ calls int }

func (s *closedTestnetSource) Network() hip4.Network { return hip4.Testnet }
func (s *closedTestnetSource) Observe(context.Context, hyperliquid.TestnetPlan) (hyperliquid.TestnetObservation, error) {
	s.calls++
	return hyperliquid.TestnetObservation{}, nil
}
func (s *closedTestnetSource) NativeOrderStatus(context.Context, hip4.Address, string) (*hip4.NativeOrderStatus, error) {
	s.calls++
	return nil, nil
}
func TestTestnetAPIDefaultClosedAndRequestBoundaries(t *testing.T) {
	j, e := execution.OpenTestnetJournal(filepath.Join(t.TempDir(), "journal"))
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	source := &closedTestnetSource{}
	session, e := hyperliquid.NewTestnetSession(hyperliquid.PendingTestnetPlan(), j, source)
	if e != nil {
		t.Fatal(e)
	}
	h, e := newTestnetAPI(session)
	if e != nil {
		t.Fatal(e)
	}
	call := func(method, path, origin, token, body, host string) int {
		r := httptest.NewRequest(method, "http://127.0.0.1:8080/api/testnet/"+path, strings.NewReader(body))
		r.Host = host
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Testnet-Session", token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.serve(w, r)
		return w.Code
	}
	for _, c := range []struct {
		path, origin, token, body, host string
		status                          int
	}{
		{"prepare", "http://127.0.0.1:3000", h.token, "{}", "127.0.0.1:8080", 403},
		{"prepare", "https://evil.example", h.token, "{}", "127.0.0.1:8080", 403},
		{"prepare", "http://127.0.0.1:3000", "wrong", "{}", "127.0.0.1:8080", 403},
		{"prepare", "http://127.0.0.1:3000", h.token, "{}", "evil.example:8080", 403},
		{"prepare?network=mainnet", "http://127.0.0.1:3000", h.token, "{}", "127.0.0.1:8080", 400},
		{"prepare", "http://127.0.0.1:3000", h.token, `{"id":"","ID":""}`, "127.0.0.1:8080", 400},
		{"prepare", "http://127.0.0.1:3000", h.token, `{"approved":true}`, "127.0.0.1:8080", 400},
		{"submit", "http://127.0.0.1:3000", h.token, `{"id":"0x1234567890abcdef1234567890abcdef","signature":{"r":"0x1","s":"0x1","v":27}}`, "127.0.0.1:8080", 403},
	} {
		if got := call("POST", c.path, c.origin, c.token, c.body, c.host); got != c.status {
			t.Errorf("%s got %d want %d", c.path, got, c.status)
		}
	}
	if source.calls != 0 {
		t.Fatal("closed mutation reached native reader")
	}
	r := httptest.NewRequest("GET", "http://127.0.0.1:8080/api/testnet/session", nil)
	w := httptest.NewRecorder()
	h.serve(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	var b struct {
		Plan    hyperliquid.TestnetPlan `json:"plan"`
		Mainnet bool                    `json:"mainnetEnabled"`
	}
	if json.Unmarshal(w.Body.Bytes(), &b) != nil || b.Plan.Approved || b.Mainnet || b.Plan.Owner != hyperliquid.ProposedTestnetOwner {
		t.Fatal(w.Body.String())
	}
}
