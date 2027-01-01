package elysium

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

func abi(v ...uint64) words {
	b, _ := Data(input(0, v...).data)
	return words(b)
}

func TestPreviewScalesAndStatus(t *testing.T) {
	if v, e := asset(300031); e != nil || v != 100300031 {
		t.Fatal(v, e)
	}
	for _, v := range []h.OutcomeEncoding{2, 4194967300, math.MaxUint64} {
		if _, e := asset(v); e == nil {
			t.Fatal(v)
		}
	}
	if decimal(math.MaxUint64, 8) != "184467440737.09551615" || decimal(1, 5) != "0.00001" {
		t.Fatal("precision")
	}
	for _, code := range []uint64{0, 1, 3} {
		s, e := decodeStatus(abi(code, 50000000, math.MaxUint32))
		if e != nil || s.Payout != nil || s.Question != nil {
			t.Fatal(s, e)
		}
	}
	s, e := decodeStatus(abi(2, 0, 2008))
	if e != nil || s.Payout == nil || *s.Payout != "0.00000000" || *s.Question != 2008 {
		t.Fatal(s, e)
	}
	for _, bad := range []words{nil, abi(2, 1), abi(4, 0, 0), abi(2, 100000001, 0), abi(2, 1, 1<<32)} {
		if _, e := decodeStatus(bad); e == nil {
			t.Fatal(bad)
		}
	}
}

func TestBookCoherence(t *testing.T) {
	r := []words{abi(8, 0, 1, 1), abi(32, 1, 49000000, 20, 1), abi(32, 1, 51000000, 20, 1), abi(49000000, 51000000), abi(50000000)}
	b, e := decodeBook(300030, Snapshot{TimeMS: 10}, r)
	if e != nil || b.Data.Coin != "#300030" || b.Data.Time != 10 || b.Data.Bids()[0].Price != "0.49000000" || b.Spot != "0.50000000" {
		t.Fatal(b, e)
	}
	for i, bad := range []words{abi(8, 1, 1, 1), abi(64, 1, 49000000, 20, 1), abi(32, 1, 51000000, 0, 1), abi(48, 51), abi(100000001)} {
		x := append([]words(nil), r...)
		x[i] = bad
		if _, e := decodeBook(300030, Snapshot{}, x); e == nil {
			t.Fatal(i)
		}
	}
	r[0] = abi(8, 0, 21, 1)
	if _, e := decodeBook(300030, Snapshot{}, r); e == nil {
		t.Fatal("partial depth")
	}
}

func TestPreviewBatch(t *testing.T) {
	const user = h.Address("0xce28056be37f02f93f944baf9ff452647356efaf")
	for _, mode := range []string{"ok", "wrongChain", "old", "lagging", "empty", "duplicate", "oversize", "future", "revert"} {
		t.Run(mode, func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				var req []struct {
					Method string
					Params []json.RawMessage
				}
				if json.NewDecoder(r.Body).Decode(&req) != nil || len(req) != 3 || req[0].Method != "eth_chainId" || req[2].Method != "eth_call" {
					t.Error("batch")
					return
				}
				var call map[string]string
				json.Unmarshal(req[2].Params[0], &call)
				if call["to"] != "0x0000000000000000000000000000000000000801" || call["data"] != "0x"+strings.Repeat("0", 24)+string(user)[2:]+fmt.Sprintf("%064x", 100201150) || string(req[2].Params[1]) != "\"latest\"" {
					t.Error(call)
				}
				now := uint64(time.Now().UnixMilli())
				var health uint64
				chain := "0x185d9"
				value := input(0, 2000000, 0, 1200000000).data
				id := 3
				switch mode {
				case "wrongChain":
					chain = "0x1863d"
				case "old":
					now -= 2000
				case "future":
					now += 5000
				case "lagging":
					health = 1
				case "empty":
					value = "0x"
				case "duplicate":
					id = 2
				case "oversize":
					value = "0x" + strings.Repeat("0", 32832)
				}
				reply := func(i int, s string) map[string]any { return map[string]any{"jsonrpc": "2.0", "id": i, "result": s} }
				result := reply(id, value)
				if mode == "revert" {
					delete(result, "result")
					result["error"] = map[string]any{"code": 3, "message": "reverted"}
				}
				json.NewEncoder(w).Encode([]any{result, reply(1, chain), reply(2, input(0, health, 0, 0, 123, now, 0, 10, 42).data)})
			})
			b, s, e := c.SpotBalance(context.Background(), user, 201150)
			if mode == "ok" {
				if e != nil || b.Total != "20.00000" || b.EntryNotional != "12.00000000" || s.Height != 123 || s.Epoch != 42 {
					t.Fatal(b, s, e)
				}
			} else if e == nil {
				t.Fatal(mode)
			}
		})
	}
}

func TestAccountABIs(t *testing.T) {
	raw := abi(100300030, 49000000, 20, 1, 50, 0, 0, 0, 0, 17, 1, 0, 45, 0, 0, 0, 0, 0, 0, 0)
	for i := range raw.word(11) {
		raw.word(11)[i] = 255
	}
	f, e := decodeFill(raw)
	if e != nil || f.Fee != -1 || !f.Buy || f.TID != 45 {
		t.Fatal(f, e)
	}
	raw.word(11)[0] = 0
	if _, e := decodeFill(raw); e == nil {
		t.Fatal("bad sign extension")
	}
	if validHeight(101, 100) || validHeight(1, 102) || !validHeight(1, 101) {
		t.Fatal("height bounds")
	}
	c, _ := New(h.Mainnet)
	if _, _, e := c.L2Book(context.Background(), 300030); e != ErrNetwork {
		t.Fatal(e)
	}
}

func TestAccountPagesAndQuotes(t *testing.T) {
	const user = h.Address("0xce28056be37f02f93f944baf9ff452647356efaf")
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		var req []struct {
			ID     int
			Params []json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Error("decode")
			return
		}
		var replies []any
		for _, q := range req {
			value := "0x185d9"
			if q.ID > 1 {
				var call map[string]string
				json.Unmarshal(q.Params[0], &call)
				switch strings.TrimLeft(call["to"][2:], "0") {
				case "e15":
					value = input(0, 0, 0, 0, 1000, uint64(time.Now().UnixMilli()), 0, 0, 0).data
				case "8f4":
					value = input(0, 21, 22, 0, 0, 999).data
				case "8f2":
					value = input(0, 32, 1, 100300030, 49000000, 20, 1, 50, 0, 0, 0, 0, 17, 1, 0, 45, 0, 0, 0, 0, 0, 0, 0).data
				case "8fc":
					value = input(0, 96, 997, 0, 1, 9, 42, 1, 3, 49000000, 1, 0, 5, 2, 995).data
				case "808":
					value = input(0, 50000000).data
				case "80e":
					value = input(0, 49000000, 51000000).data
				default:
					t.Error(call)
				}
			}
			replies = append(replies, map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": value})
		}
		json.NewEncoder(w).Encode(replies)
	})
	ctx := context.Background()
	f, s, e := c.Fills(ctx, user, 2)
	if e != nil || len(f.Rows) != 1 || f.Rows[0].OID != 17 || f.Height != 999 || s.Height != 1000 {
		t.Fatal(f, s, e)
	}
	o, s, e := c.OpenOrders(ctx, user, 300030)
	if e != nil || o.Height != 997 || o.Truncated || len(o.Rows) != 1 || o.Rows[0].LimitPrice != "0.49000000" || o.Rows[0].Remaining != "3" {
		t.Fatal(o, s, e)
	}
	p, _, e := c.SpotPx(ctx, 300030)
	if e != nil || p != "0.50000000" {
		t.Fatal(p, e)
	}
	q, _, e := c.BBO(ctx, 300030)
	if e != nil || q.Ask != "0.51000000" {
		t.Fatal(q, e)
	}
}

func TestRegistryRead(t *testing.T) {
	const emitter = h.Address("0x1111111111111111111111111111111111111111")
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		var req []struct {
			Method string
			Params []json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req) != 3 || req[2].Method != "eth_call" {
			t.Error("bad batch")
			return
		}
		var q map[string]string
		json.Unmarshal(req[2].Params[0], &q)
		if q["to"] != "0x0000000000000000000000000000000000003335" || q["data"] != "0x529a5e26"+strings.Repeat("0", 24)+string(emitter)[2:] {
			t.Error(q)
		}
		fmt.Fprintf(w, `[{"jsonrpc":"2.0","id":1,"result":"0x185d9"},{"jsonrpc":"2.0","id":2,"result":"%s"},{"jsonrpc":"2.0","id":3,"result":"0x000000000000000300000007%s"}]`, input(0, 0, 0, 0, 123, uint64(time.Now().UnixMilli()), 0, 10, 42).data, strings.Repeat("a", 40))
	})
	link, snap, e := c.AccountLink(context.Background(), emitter)
	if e != nil || link.Emitter != emitter || link.Core != "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || link.Epoch != 3 || link.Rotation != 7 || snap.Epoch != 42 {
		t.Fatal(link, snap, e)
	}
	for _, bad := range []words{nil, make(words, 33), append(words{1}, make(words, 31)...), append(words{0, 0, 0, 0, 1}, make(words, 27)...)} {
		if _, e := decodeLink(emitter, bad); e == nil {
			t.Fatal("invalid link")
		}
	}
}
