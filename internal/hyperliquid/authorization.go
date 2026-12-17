// Package hyperliquid prepares and verifies native actions without private keys.
// Generic adapters remain disabled; TestnetSession requires bounded explicit
// approval before its fixed testnet-only transport can be invoked.
package hyperliquid

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/execution"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	secp "github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
	"golang.org/x/crypto/sha3"
)

var (
	ErrAuthorization = errors.New("native authorization mismatch or expired")
	ErrConstraints   = errors.New("HIP-4 executable tick, lot and minimum remain unverified")
	ErrDisabled      = errors.New("public native execution disabled; fixture transport only")
	ErrUnknown       = errors.New("ambiguous native result; reconcile original provider without resubmission")
	ErrResponse      = errors.New("invalid native response")
)

type Signature struct {
	R string `json:"r"`
	S string `json:"s"`
	V uint8  `json:"v"`
}
type Prepared struct {
	intent   execution.Intent
	nonce    uint64
	expires  uint64
	purpose  string
	cancelID string
	action   json.RawMessage
	packed   []byte
	hash     [32]byte
	digest   [32]byte
}
type Preview struct {
	Provider     string          `json:"provider"`
	Network      hip4.Network    `json:"network"`
	Owner        string          `json:"owner"`
	Signer       string          `json:"signer"`
	Nonce        string          `json:"nonce"`
	ExpiresAfter string          `json:"expiresAfter"`
	Purpose      string          `json:"purpose"`
	Action       json.RawMessage `json:"action"`
	ActionHash   string          `json:"actionHash"`
	Digest       string          `json:"digest"`
	LiveEnabled  bool            `json:"liveEnabled"`
	Blocker      string          `json:"blocker"`
	TypedData    map[string]any  `json:"typedData"`
}

func hash(parts ...[]byte) [32]byte {
	h := sha3.NewLegacyKeccak256()
	for _, p := range parts {
		h.Write(p)
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}
func word(v uint64) []byte      { b := make([]byte, 32); binary.BigEndian.PutUint64(b[24:], v); return b }
func hexHash(h [32]byte) string { return "0x" + hex.EncodeToString(h[:]) }
func canonical(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
func validTime(nonce, expires uint64, now time.Time) bool {
	if now.UnixMilli() <= 0 || nonce == 0 || expires == 0 {
		return false
	}
	t := uint64(now.UnixMilli())
	// Native window plus a narrower application authorization lifetime (5 min).
	return t > 172800000 && nonce > t-172800000 && nonce < t+86400000 && expires > t && expires <= t+300000
}
func seal(i execution.Intent, nonce uint64, purpose string, action []byte, packed []byte, now time.Time) (Prepared, error) {
	if i.Validate() != nil || i.Binding.Provider != "hyperliquid" || i.Binding.Owner != i.Binding.Signer || i.Native.Digest != "" {
		return Prepared{}, ErrAuthorization
	}
	expires := uint64(i.ExpiresAt.UnixMilli())
	if !validTime(nonce, expires, now) {
		return Prepared{}, ErrAuthorization
	}
	p := Prepared{intent: i, nonce: nonce, expires: expires, purpose: purpose, action: append([]byte(nil), action...), packed: append([]byte(nil), packed...)}
	tail := make([]byte, 8)
	binary.BigEndian.PutUint64(tail, nonce)
	expiry := make([]byte, 8)
	binary.BigEndian.PutUint64(expiry, expires)
	p.hash = hash(p.packed, tail, []byte{0}, []byte{0}, expiry) // no vault; expiresAfter always bound
	domainType := hash([]byte("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"))
	name := hash([]byte("Exchange"))
	version := hash([]byte("1"))
	domain := hash(domainType[:], name[:], version[:], word(1337), word(0))
	source := "b"
	if i.Binding.Network == hip4.Mainnet {
		source = "a"
	}
	sourceHash := hash([]byte(source))
	agentType := hash([]byte("Agent(string source,bytes32 connectionId)"))
	agent := hash(agentType[:], sourceHash[:], p.hash[:])
	p.digest = hash([]byte{0x19, 0x01}, domain[:], agent[:])
	return p, nil
}

// PrepareOrder validates only established structural constraints. It does not
// infer executable ticks/lots/minimums from generic spot rules or book values.
// The returned action can be inspected/signed with PUBLIC TEST KEYS offline;
// executable authorization stays gated by ValidateExecutable.
func PrepareOrder(i execution.Intent, nonce uint64, now time.Time) (Prepared, error) {
	if i.Validate() != nil {
		return Prepared{}, ErrAuthorization
	}
	asset, _ := strconv.ParseUint(i.Binding.AssetID, 10, 64)
	type limit struct {
		TIF string `json:"tif"`
	}
	type kind struct {
		Limit limit `json:"limit"`
	}
	type order struct {
		Asset  uint64 `json:"a"`
		Buy    bool   `json:"b"`
		Price  string `json:"p"`
		Size   string `json:"s"`
		Reduce bool   `json:"r"`
		Type   kind   `json:"t"`
		Client string `json:"c"`
	}
	o := order{asset, i.Direction == "buy", canonical(i.Price.String()), canonical(i.Quantity.String()), false, kind{limit{i.TimeInForce}}, i.Binding.ClientOrderID}
	action, _ := json.Marshal(struct {
		Type     string  `json:"type"`
		Orders   []order `json:"orders"`
		Grouping string  `json:"grouping"`
	}{"order", []order{o}, "na"})
	packed := mpMap(pair{"type", "order"}, pair{"orders", []any{[]pair{{"a", asset}, {"b", o.Buy}, {"p", o.Price}, {"s", o.Size}, {"r", false}, {"t", []pair{{"limit", []pair{{"tif", i.TimeInForce}}}}}, {"c", o.Client}}}}, pair{"grouping", "na"})
	return seal(i, nonce, "order", action, packed, now)
}
func PrepareCancel(i execution.Intent, oid string, nonce uint64, now time.Time) (Prepared, error) {
	asset, e := strconv.ParseUint(i.Binding.AssetID, 10, 64)
	if e != nil {
		return Prepared{}, ErrAuthorization
	}
	var action []byte
	var packed []byte
	if oid == "" {
		action, _ = json.Marshal(struct {
			Type    string `json:"type"`
			Cancels []struct {
				Asset  uint64 `json:"asset"`
				Client string `json:"cloid"`
			} `json:"cancels"`
		}{"cancelByCloid", []struct {
			Asset  uint64 `json:"asset"`
			Client string `json:"cloid"`
		}{{asset, i.Binding.ClientOrderID}}})
		packed = mpMap(pair{"type", "cancelByCloid"}, pair{"cancels", []any{[]pair{{"asset", asset}, {"cloid", i.Binding.ClientOrderID}}}})
	} else {
		id, e := strconv.ParseUint(oid, 10, 64)
		if e != nil || id == 0 || strconv.FormatUint(id, 10) != oid {
			return Prepared{}, ErrAuthorization
		}
		action, _ = json.Marshal(struct {
			Type    string `json:"type"`
			Cancels []struct {
				Asset uint64 `json:"a"`
				ID    uint64 `json:"o"`
			} `json:"cancels"`
		}{"cancel", []struct {
			Asset uint64 `json:"a"`
			ID    uint64 `json:"o"`
		}{{asset, id}}})
		packed = mpMap(pair{"type", "cancel"}, pair{"cancels", []any{[]pair{{"a", asset}, {"o", id}}}})
	}
	p, err := seal(i, nonce, "cancel", action, packed, now)
	p.cancelID = oid
	return p, err
}
func (p Prepared) ValidateExecutable() error { return ErrConstraints } // no invented activation policy
func (p Prepared) Preview() Preview {
	source := "b"
	if p.intent.Binding.Network == hip4.Mainnet {
		source = "a"
	}
	typed := map[string]any{"domain": map[string]any{"name": "Exchange", "version": "1", "chainId": 1337, "verifyingContract": "0x0000000000000000000000000000000000000000"}, "primaryType": "Agent", "types": map[string]any{"Agent": []map[string]string{{"name": "source", "type": "string"}, {"name": "connectionId", "type": "bytes32"}}, "EIP712Domain": []map[string]string{{"name": "name", "type": "string"}, {"name": "version", "type": "string"}, {"name": "chainId", "type": "uint256"}, {"name": "verifyingContract", "type": "address"}}}, "message": map[string]any{"source": source, "connectionId": hexHash(p.hash)}}
	return Preview{"hyperliquid", p.intent.Binding.Network, p.intent.Binding.Owner, p.intent.Binding.Signer, strconv.FormatUint(p.nonce, 10), strconv.FormatUint(p.expires, 10), p.purpose, append(json.RawMessage(nil), p.action...), hexHash(p.hash), hexHash(p.digest), false, ErrConstraints.Error(), typed}
}

// Verify recovers the direct native owner; there are no agent, vault or
// subaccount exceptions. No backend private-key signing operation exists.
func (p Prepared) Verify(s Signature, now time.Time) error {
	if p.purpose == "" || !validTime(p.nonce, p.expires, now) || (s.V != 27 && s.V != 28) {
		return ErrAuthorization
	}
	compact := make([]byte, 65)
	compact[0] = s.V
	for i, str := range []string{s.R, s.S} {
		if !strings.HasPrefix(str, "0x") || len(str) > 66 || len(str) <= 2 {
			return ErrAuthorization
		}
		h := str[2:]
		if len(h)%2 != 0 {
			h = "0" + h
		}
		b, e := hex.DecodeString(h)
		if e != nil {
			return ErrAuthorization
		}
		var scalar secp.ModNScalar
		if scalar.SetByteSlice(b) || scalar.IsZero() || (i == 1 && scalar.IsOverHalfOrder()) {
			return ErrAuthorization
		}
		copy(compact[1+i*32+32-len(b):1+(i+1)*32], b)
	}
	pub, _, err := ecdsa.RecoverCompact(compact, p.digest[:])
	if err != nil {
		return ErrAuthorization
	}
	h := hash(pub.SerializeUncompressed()[1:])
	owner := "0x" + hex.EncodeToString(h[12:])
	if owner != p.intent.Binding.Owner || owner != p.intent.Binding.Signer {
		return ErrAuthorization
	}
	return nil
}
func (p Prepared) envelope(s Signature) ([]byte, error) {
	return json.Marshal(struct {
		Action    json.RawMessage `json:"action"`
		Nonce     uint64          `json:"nonce"`
		Signature Signature       `json:"signature"`
		Vault     any             `json:"vaultAddress"`
		Expires   uint64          `json:"expiresAfter"`
	}{p.action, p.nonce, s, nil, p.expires})
}

// Minimal ordered MessagePack encoder for the closed native action schema.
// Map field order is explicit and independently checked against Python msgpack.
type pair struct {
	k string
	v any
}

func mpMap(p ...pair) []byte { return mp(p) }
func mp(v any) []byte {
	switch n := v.(type) {
	case []pair:
		b := []byte{0x80 | byte(len(n))}
		for _, p := range n {
			b = append(b, mp(p.k)...)
			b = append(b, mp(p.v)...)
		}
		return b
	case []any:
		b := []byte{0x90 | byte(len(n))}
		for _, v := range n {
			b = append(b, mp(v)...)
		}
		return b
	case bool:
		if n {
			return []byte{0xc3}
		}
		return []byte{0xc2}
	case string:
		b := []byte{}
		if len(n) < 32 {
			b = append(b, 0xa0|byte(len(n)))
		} else if len(n) <= 255 {
			b = append(b, 0xd9, byte(len(n)))
		} else {
			b = make([]byte, 3)
			b[0] = 0xda
			binary.BigEndian.PutUint16(b[1:], uint16(len(n)))
		}
		return append(b, []byte(n)...)
	case uint64:
		if n < 128 {
			return []byte{byte(n)}
		}
		if n <= 255 {
			return []byte{0xcc, byte(n)}
		}
		if n <= 65535 {
			b := []byte{0xcd, 0, 0}
			binary.BigEndian.PutUint16(b[1:], uint16(n))
			return b
		}
		if n <= 4294967295 {
			b := make([]byte, 5)
			b[0] = 0xce
			binary.BigEndian.PutUint32(b[1:], uint32(n))
			return b
		}
		b := make([]byte, 9)
		b[0] = 0xcf
		binary.BigEndian.PutUint64(b[1:], n)
		return b
	default:
		panic("unsupported closed action field")
	}
}
