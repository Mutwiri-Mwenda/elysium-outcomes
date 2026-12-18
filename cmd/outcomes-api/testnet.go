package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/execution"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/hyperliquid"
)

type testnetAPI struct {
	session *hyperliquid.TestnetSession
	token   string
}

func newTestnetAPI(session *hyperliquid.TestnetSession) (*testnetAPI, error) {
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		return nil, e
	}
	return &testnetAPI{session, hex.EncodeToString(b[:])}, nil
}
func (h *testnetAPI) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if len(r.URL.Path) > 256 {
		jsonError(w, 400, "Path too long")
		return
	}
	host, _, e := net.SplitHostPort(r.Host)
	if e != nil || host != "127.0.0.1" {
		jsonError(w, 403, "Local testnet session required")
		return
	}
	origin := r.Header.Get("Origin")
	if origin != "" && origin != "http://127.0.0.1:3000" {
		jsonError(w, 403, "Untrusted origin")
		return
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		jsonError(w, 403, "Cross-site request refused")
		return
	}
	if len(r.URL.RawQuery) > 32 || (r.URL.RawQuery != "" && r.URL.RawQuery != "network=testnet") {
		jsonError(w, 400, "Testnet only")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	write := func(value any, err error) {
		if err != nil {
			status := 409
			message := "Testnet operation blocked"
			if errors.Is(err, hyperliquid.ErrApproval) {
				status = 403
				message = "Explicit testnet approval required"
			} else if errors.Is(err, hyperliquid.ErrPreflight) {
				message = "Account, collateral, market or rule preflight is not ready"
			} else if errors.Is(err, hyperliquid.ErrUnknown) {
				message = "Native outcome unknown; reconcile the original order. Do not resubmit"
			} else if errors.Is(err, execution.ErrDuplicate) {
				message = "Order identity already reserved or dispatched"
			} else if errors.Is(err, hyperliquid.ErrAuthorization) {
				status = 403
				message = "Authorization does not match this immutable order"
			}
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]any{"error": message, "record": value})
			return
		}
		json.NewEncoder(w).Encode(value)
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/testnet/")
	if r.Method == "GET" {
		switch path {
		case "session":
			rows, e := h.session.Records()
			write(map[string]any{"network": "testnet", "plan": h.session.Plan(), "csrfToken": h.token, "records": rows, "rules": map[string]any{"tick": "0.00001", "lot": "1", "minimumNotional": "1", "quote": "USDC", "buyFee": "0", "builderFee": "0", "source": hyperliquid.TestnetRulesURL, "sourceSHA256": hyperliquid.TestnetRulesSHA256}, "mainnetEnabled": false}, e)
		case "preflight":
			o, e := h.session.Check(ctx)
			write(o, e)
		default:
			jsonError(w, 404, "Testnet route not found")
		}
		return
	}
	if r.Method != "POST" {
		w.Header().Set("Allow", "GET, POST")
		jsonError(w, 405, "Method not allowed")
		return
	}
	if origin != "http://127.0.0.1:3000" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Testnet-Session")), []byte(h.token)) != 1 {
		jsonError(w, 403, "Testnet session or origin mismatch")
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		jsonError(w, 415, "JSON required")
		return
	}
	body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if e != nil {
		jsonError(w, 400, "Invalid bounded request")
		return
	}
	var input struct {
		ID        string                `json:"id"`
		Signature hyperliquid.Signature `json:"signature"`
	}
	// Decode to an exact schema; repeated keys are never accepted for a financial request.
	if !uniqueRequestJSON(body) {
		jsonError(w, 400, "Invalid or duplicate JSON fields")
		return
	}
	d := json.NewDecoder(strings.NewReader(string(body)))
	d.DisallowUnknownFields()
	if d.Decode(&input) != nil || d.Decode(new(any)) != io.EOF {
		jsonError(w, 400, "Invalid testnet request")
		return
	}
	if path != "prepare" && (!validOrderReference(input.ID)) {
		jsonError(w, 400, "Invalid order identity")
		return
	}
	switch path {
	case "prepare":
		if input.ID != "" || input.Signature != (hyperliquid.Signature{}) {
			jsonError(w, 400, "Server prepares immutable identity")
			return
		}
		v, e := h.session.Prepare(ctx)
		write(v, e)
	case "review":
		v, e := h.session.Review(input.ID)
		write(v, e)
	case "authorize":
		v, e := h.session.Authorize(input.ID, input.Signature)
		write(v, e)
	case "submit":
		v, e := h.session.Submit(ctx, input.ID, input.Signature)
		write(v, e)
	case "prepare-cancel":
		v, e := h.session.PrepareCancellation(input.ID)
		write(v, e)
	case "cancel":
		v, e := h.session.Cancel(ctx, input.ID, input.Signature)
		write(v, e)
	case "reconcile":
		v, e := h.session.Reconcile(ctx, input.ID)
		write(v, e)
	default:
		jsonError(w, 404, "Testnet route not found")
	}
}
func validOrderReference(s string) bool {
	if len(s) != 34 || !strings.HasPrefix(s, "0x") {
		return false
	}
	_, e := hex.DecodeString(s[2:])
	return e == nil && s == strings.ToLower(s)
}
func uniqueRequestJSON(b []byte) bool {
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.UseNumber()
	var walk func(int) bool
	walk = func(depth int) bool {
		if depth > 8 {
			return false
		}
		v, e := d.Token()
		if e != nil {
			return false
		}
		if q, ok := v.(json.Delim); ok {
			if q != '{' && q != '[' {
				return false
			}
			keys := map[string]bool{}
			for d.More() {
				if q == '{' {
					key, e := d.Token()
					s, ok := key.(string)
					s = strings.ToLower(s)
					if e != nil || !ok || keys[s] {
						return false
					}
					keys[s] = true
				}
				if !walk(depth + 1) {
					return false
				}
			}
			end, e := d.Token()
			return e == nil && ((q == '{' && end == json.Delim('}')) || (q == '[' && end == json.Delim(']')))
		}
		return true
	}
	if !walk(0) {
		return false
	}
	_, e := d.Token()
	return e == io.EOF
}
