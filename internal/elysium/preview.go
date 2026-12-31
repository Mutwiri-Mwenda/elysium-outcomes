package elysium

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"time"

	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

var ErrStale = errors.New("EL1Read snapshot unavailable or stale")

// Snapshot identifies the sequencer's pin. Live calls in a batch may sample
// adjacent heights. Account observations carry their own explicit heights.
type Snapshot struct {
	Height     uint64    `json:"coreHeight,string"`
	TimeMS     uint64    `json:"coreTimeMs,string"`
	Epoch      uint64    `json:"epoch,string"`
	AgeMS      uint64    `json:"ageMs,string"`
	ObservedAt time.Time `json:"observedAt"`
}

func (s Snapshot) Fresh(now time.Time) bool {
	ms := now.UnixMilli()
	return !s.ObservedAt.IsZero() && !s.ObservedAt.After(now) && now.Sub(s.ObservedAt) < 2*time.Second && s.Height > 0 && s.TimeMS > 0 && ms > 0 && s.TimeMS <= uint64(ms) && uint64(ms)-s.TimeMS < 2000 && s.AgeMS < 2000
}

type call struct {
	addr uint16
	data string
}

func input(addr uint16, args ...uint64) call {
	d := "0x"
	for _, v := range args {
		d += fmt.Sprintf("%064x", v)
	}
	return call{addr, d}
}

func account(addr uint16, user h.Address, args ...uint64) (call, error) {
	if err := user.Validate(); err != nil {
		return call{}, err
	}
	c := input(addr, args...)
	c.data = "0x000000000000000000000000" + string(user)[2:] + c.data[2:]
	return c, nil
}

// latest is private to these fixed precompile calls. The generic RPC API
// continues to require a numeric block and never accepts a caller's batch.
func (c *Client) latest(ctx context.Context, calls ...call) (Snapshot, []words, error) {
	var zero Snapshot
	if c.network.Name != h.Testnet || c.provider != "elysium" {
		return zero, nil, ErrNetwork
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	select {
	case admission <- struct{}{}:
		defer func() { <-admission }()
	default:
		return zero, nil, ErrAdmission
	}
	if err := limiter.WaitN(ctx, len(calls)+2); err != nil {
		return zero, nil, err
	}
	type request struct {
		Version string `json:"jsonrpc"`
		ID      int    `json:"id"`
		Method  string `json:"method"`
		Params  []any  `json:"params"`
	}
	q := []request{{"2.0", 1, "eth_chainId", []any{}}}
	for _, v := range append([]call{{0xe15, "0x200d2ed2"}}, calls...) {
		q = append(q, request{"2.0", len(q) + 1, "eth_call", []any{map[string]string{"to": fmt.Sprintf("0x%040x", v.addr), "data": v.data}, "latest"}})
	}
	body, err := json.Marshal(q)
	if err != nil {
		return zero, nil, err
	}
	raw, err := c.post(ctx, body)
	if err != nil {
		return zero, nil, err
	}
	var replies []struct {
		Version string    `json:"jsonrpc"`
		ID      int       `json:"id"`
		Result  string    `json:"result"`
		Error   *RPCError `json:"error"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&replies) != nil || len(replies) != len(q) {
		return zero, nil, ErrMalformed
	}
	results := make([]string, len(q))
	for _, r := range replies {
		if r.Version != "2.0" || r.ID < 1 || r.ID > len(q) || results[r.ID-1] != "" {
			return zero, nil, ErrMalformed
		}
		if r.Error != nil {
			return zero, nil, r.Error
		}
		if r.Result == "" || len(r.Result) > 32770 {
			return zero, nil, ErrMalformed
		}
		results[r.ID-1] = r.Result
	}
	if id, e := Quantity(results[0]); e != nil || id != 99801 {
		return zero, nil, ErrNetwork
	}
	out := make([]words, len(results)-1)
	for i, s := range results[1:] {
		b, e := Data(s)
		if e != nil || len(b) == 0 || len(b)%32 != 0 {
			return zero, nil, ErrMalformed
		}
		out[i] = words(b)
	}
	v, err := out[0].uints(8, 8, 64, 64, 64, 64, 64, 64)
	if err != nil {
		return zero, nil, err
	}
	now := time.Now().UTC()
	snap := Snapshot{v[3], v[4], v[7], v[6], now}
	if v[0] != 0 || v[1] != 0 || !snap.Fresh(now) {
		return zero, nil, ErrStale
	}
	return snap, out[1:], nil
}

type words []byte

func (w words) word(i int) []byte { return w[32*i : 32*(i+1)] }

func (w words) uints(widths ...int) ([]uint64, error) {
	if len(w) != len(widths)*32 {
		return nil, ErrMalformed
	}
	out := make([]uint64, len(widths))
	for i, width := range widths {
		n := new(big.Int).SetBytes(w.word(i))
		if n.BitLen() > width {
			return nil, ErrMalformed
		}
		out[i] = n.Uint64()
	}
	return out, nil
}

func asset(enc h.OutcomeEncoding) (uint64, error) {
	id, e := enc.Asset()
	if e != nil || id > math.MaxUint32 {
		return 0, ErrMalformed
	}
	return uint64(id), nil
}

func decimal(raw uint64, scale int) h.Decimal {
	return h.Decimal(new(big.Rat).SetFrac(new(big.Int).SetUint64(raw), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)).FloatString(scale))
}

type Status struct {
	Code     uint8
	Question *uint32
	Payout   *h.Decimal
}

func decodeStatus(w words) (Status, error) {
	v, e := w.uints(8, 64, 32)
	if e != nil || v[0] > 3 {
		return Status{}, ErrMalformed
	}
	s := Status{Code: uint8(v[0])}
	if v[2] != math.MaxUint32 {
		q := uint32(v[2])
		s.Question = &q
	}
	if s.Code == 2 {
		if v[1] > 1e8 {
			return Status{}, ErrMalformed
		}
		p := decimal(v[1], 8)
		s.Payout = &p
	}
	return s, nil
}

func (c *Client) OutcomeStatus(ctx context.Context, id h.OutcomeID) (Status, Snapshot, error) {
	if id > math.MaxUint32 {
		return Status{}, Snapshot{}, ErrMalformed
	}
	s, r, e := c.latest(ctx, input(0x814, uint64(id)))
	if e != nil {
		return Status{}, s, e
	}
	v, e := decodeStatus(r[0])
	return v, s, e
}

func (c *Client) SpotBalance(ctx context.Context, user h.Address, enc h.OutcomeEncoding) (h.SpotBalance, Snapshot, error) {
	var b h.SpotBalance
	a, e := asset(enc)
	if e != nil {
		return b, Snapshot{}, e
	}
	q, e := account(0x801, user, a)
	if e != nil {
		return b, Snapshot{}, e
	}
	s, r, e := c.latest(ctx, q)
	if e != nil {
		return b, s, e
	}
	v, e := r[0].uints(64, 64, 64)
	if e != nil || v[1] > v[0] {
		return b, s, ErrMalformed
	}
	token, _ := enc.Token()
	return h.SpotBalance{Coin: h.Coin(token), Total: decimal(v[0], 5), Hold: decimal(v[1], 5), EntryNotional: decimal(v[2], 8)}, s, nil
}
