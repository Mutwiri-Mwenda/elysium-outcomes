package elysium

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"math/big"

	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

// Fill retains raw integers because a user page may contain multiple markets,
// base precisions and fee currencies. No implicit outcome scaling is safe.
type Fill struct {
	Asset                                   uint32
	Price, Size, TimeMS                     uint64
	Buy, Crossed                            bool
	StartPosition, Cloid                    *big.Int
	Direction, Hash                         [32]byte
	ClosedPnL, Fee, BuilderFee, DeployerFee int64
	OID, TID, FeeToken, TwapID              uint64
	LiquidatedUser, Builder                 h.Address
}

type FillPage struct {
	First, Next, TwapFirst, TwapNext, Height uint64
	Rows                                     []Fill
}

type Order struct {
	Cloid                                   *big.Int
	OID                                     uint64
	Buy                                     bool
	Remaining, LimitPrice, Original, Filled h.Decimal
	State                                   uint8
	Status                                  [32]byte
	StatusHeight                            uint64
}

type OpenPage struct {
	Height    uint64
	Truncated bool
	Rows      []Order
}

// Negative widths require canonical two's-complement sign extension.
func (w words) fields(widths ...int) ([]*big.Int, error) {
	if len(w) != len(widths)*32 {
		return nil, ErrMalformed
	}
	v := make([]*big.Int, len(widths))
	for i, width := range widths {
		n := new(big.Int).SetBytes(w.word(i))
		if width < 0 {
			if n.Bit(255) != 0 {
				n.Sub(n, new(big.Int).Lsh(big.NewInt(1), 256))
			}
			bound := new(big.Int).Lsh(big.NewInt(1), uint(-width-1))
			if n.Cmp(bound) >= 0 || n.Cmp(bound.Neg(bound)) < 0 {
				return nil, ErrMalformed
			}
		} else if n.BitLen() > width {
			return nil, ErrMalformed
		}
		v[i] = n
	}
	return v, nil
}

func decodeFill(w words) (Fill, error) {
	v, e := w.fields(32, 64, 64, 1, 64, -128, 256, -64, 256, 64, 1, -64, 64, 64, 64, 128, -64, 160, 160, -64)
	if e != nil {
		return Fill{}, e
	}
	addr := func(i int) h.Address { return h.Address("0x" + hex.EncodeToString(w.word(i)[12:])) }
	return Fill{
		Asset:          uint32(v[0].Uint64()),
		Price:          v[1].Uint64(),
		Size:           v[2].Uint64(),
		Buy:            v[3].Sign() != 0,
		TimeMS:         v[4].Uint64(),
		StartPosition:  v[5],
		Direction:      [32]byte(w.word(6)),
		ClosedPnL:      v[7].Int64(),
		Hash:           [32]byte(w.word(8)),
		OID:            v[9].Uint64(),
		Crossed:        v[10].Sign() != 0,
		Fee:            v[11].Int64(),
		TID:            v[12].Uint64(),
		FeeToken:       v[13].Uint64(),
		TwapID:         v[14].Uint64(),
		Cloid:          v[15],
		BuilderFee:     v[16].Int64(),
		LiquidatedUser: addr(17),
		Builder:        addr(18),
		DeployerFee:    v[19].Int64(),
	}, nil
}

func validHeight(h, pin uint64) bool { return h != 0 && h <= pin && pin-h <= 100 }

func (c *Client) Fills(ctx context.Context, user h.Address, page uint64) (FillPage, Snapshot, error) {
	var p FillPage
	info, e := account(0x8f4, user)
	if e != nil {
		return p, Snapshot{}, e
	}
	q, _ := account(0x8f2, user, page)
	s, r, e := c.latest(ctx, info, q)
	if e != nil {
		return p, s, e
	}
	v, e := r[0].uints(64, 64, 64, 64, 64)
	if e != nil || v[0] > v[1] || v[2] > v[3] || len(r[1]) < 64 || page > ^uint64(0)/10-1 {
		return p, s, ErrMalformed
	}
	if !validHeight(v[4], s.Height) {
		return p, s, ErrStale
	}
	head, e := r[1][:64].uints(64, 64)
	start, end := max(v[0], page*10), min(v[1], page*10+10)
	if e != nil || head[0] != 32 || head[1] != max(end, start)-start || len(r[1]) != 64+640*int(head[1]) {
		return p, s, ErrMalformed
	}
	p = FillPage{v[0], v[1], v[2], v[3], v[4], nil}
	for row := r[1][64:]; len(row) > 0; row = row[640:] {
		f, e := decodeFill(row[:640])
		if e != nil {
			return FillPage{}, s, e
		}
		p.Rows = append(p.Rows, f)
	}
	return p, s, nil
}

func (c *Client) OpenOrders(ctx context.Context, user h.Address, enc h.OutcomeEncoding) (OpenPage, Snapshot, error) {
	var p OpenPage
	a, e := asset(enc)
	if e != nil {
		return p, Snapshot{}, e
	}
	q, e := account(0x8fc, user, a, 48)
	if e != nil {
		return p, Snapshot{}, e
	}
	s, r, e := c.latest(ctx, q)
	if e != nil {
		return p, s, e
	}
	if len(r[0]) < 128 {
		return p, s, ErrMalformed
	}
	v, e := r[0][:128].uints(64, 64, 1, 64)
	if e != nil || v[0] != 96 || v[3] > 48 || len(r[0]) != 128+320*int(v[3]) {
		return p, s, ErrMalformed
	}
	if !validHeight(v[1], s.Height) {
		return p, s, ErrStale
	}
	p.Height, p.Truncated = v[1], v[2] == 1
	for row := r[0][128:]; len(row) > 0; row = row[320:] {
		x, e := row[:320].fields(128, 64, 1, 64, 64, 8, 256, 64, 64, 64)
		if e != nil || x[4].Uint64() > 1e8 || x[5].Uint64() > 5 || x[3].Cmp(x[7]) > 0 || x[7].Uint64()-x[3].Uint64() != x[8].Uint64() || x[9].Uint64() > p.Height {
			return OpenPage{}, s, ErrMalformed
		}
		p.Rows = append(p.Rows, Order{
			Cloid: x[0],
			OID:   x[1].Uint64(),
			Buy:   x[2].Sign() != 0,
			Remaining: decimal(x[3].Uint64(),
				0),
			LimitPrice: decimal(x[4].Uint64(),
				8),
			State:  uint8(x[5].Uint64()),
			Status: [32]byte(row.word(6)),
			Original: decimal(x[7].Uint64(),
				0),
			Filled: decimal(x[8].Uint64(),
				0),
			StatusHeight: x[9].Uint64(),
		})
	}
	return p, s, nil
}

// RegistryLink identifies an emitter's requested account, never its authority.
type RegistryLink struct {
	Emitter  h.Address `json:"emitter"`
	Core     h.Address `json:"core"`
	Epoch    uint32    `json:"keyEpoch"`
	Rotation uint32    `json:"rotation"`
}

// AccountLink reads the testnet registry alongside the usual chain and
// EL1Read health checks. Registry key epoch is independent of the data pin.
func (c *Client) AccountLink(ctx context.Context, emitter h.Address) (RegistryLink, Snapshot, error) {
	q, err := account(0x3335, emitter)
	if err != nil || emitter == zeroAddress {
		return RegistryLink{}, Snapshot{}, ErrMalformed
	}
	q.data = "0x529a5e26" + q.data[2:]
	snap, out, err := c.latest(ctx, q)
	if err != nil {
		return RegistryLink{}, Snapshot{}, err
	}
	link, err := decodeLink(emitter, out[0])
	return link, snap, err
}

const zeroAddress = "0x0000000000000000000000000000000000000000"

func decodeLink(emitter h.Address, w words) (RegistryLink, error) {
	if len(w) != 32 || binary.BigEndian.Uint32(w) != 0 {
		return RegistryLink{}, ErrMalformed
	}
	core := h.Address("0x" + hex.EncodeToString(w[12:]))
	epoch, rotation := binary.BigEndian.Uint32(w[4:]), binary.BigEndian.Uint32(w[8:])
	if core == zeroAddress && (epoch != 0 || rotation != 0) {
		return RegistryLink{}, ErrMalformed
	}
	return RegistryLink{emitter, core, epoch, rotation}, nil
}
