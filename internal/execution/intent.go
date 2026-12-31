// Package execution contains distinct simulation, offline native-wire and
// bounded native testnet lifecycle/recovery modes. It never submits transactions.
package execution

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

var (
	ErrInvalid        = errors.New("invalid simulation intent or transition")
	ErrBinding        = errors.New("execution binding mismatch")
	ErrDuplicate      = errors.New("intent identity already exists")
	ErrIntentNotFound = errors.New("simulation intent not found")
	ErrJournal        = errors.New("journal unavailable or corrupt; recovery review required")
	idPattern         = regexp.MustCompile(`^0x[0-9a-f]{32}$`)
	amountPattern     = regexp.MustCompile(`^(0|[1-9][0-9]{0,127})(\.[0-9]{1,128})?$`)
)

// Binding remains immutable through authorization, cancellation and recovery.
// Identifiers and amounts use text so JSON consumers cannot lose precision.
type Binding struct {
	Provider      string       `json:"provider"`
	Network       hip4.Network `json:"network"`
	Owner         string       `json:"owner"`
	Signer        string       `json:"signer"`
	OutcomeID     string       `json:"outcomeId"`
	Side          uint8        `json:"side"`
	AssetID       string       `json:"assetId"`
	ClientOrderID string       `json:"clientOrderId"`
}

type Intent struct {
	ApprovalID  string              `json:"approvalId,omitempty"`
	Binding     Binding             `json:"binding"`
	Direction   string              `json:"direction"`
	TimeInForce string              `json:"timeInForce"`
	Price       hip4.Decimal        `json:"price"`
	Quantity    hip4.Decimal        `json:"quantity"`
	ExpiresAt   time.Time           `json:"expiresAt"`
	Native      NativeAuthorization `json:"nativeAuthorization,omitzero"`
}

// NativeAuthorization is an offline verified action commitment, not a stored
// signature. A public execution route must not use this model as authentication.
type NativeAuthorization struct {
	Nonce        uint64 `json:"nonce,string"`
	ExpiresAfter uint64 `json:"expiresAfter,string"`
	ActionHash   string `json:"actionHash"`
	Digest       string `json:"digest"`
}

func (a NativeAuthorization) Valid() bool {
	if a.Nonce == 0 || a.ExpiresAfter == 0 {
		return false
	}
	for _, s := range []string{a.ActionHash, a.Digest} {
		if len(s) != 66 || !strings.HasPrefix(s, "0x") {
			return false
		}
		for _, r := range s[2:] {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
				return false
			}
		}
	}
	return true
}

// Validate checks structural and exact-value constraints only. It does NOT
// establish market existence, spendability, executable ticks/lots or signing.
func (i Intent) Validate() error {
	b := i.Binding
	if (b.Provider != "elysium" && b.Provider != "hyperliquid") || (b.Network != hip4.Mainnet && b.Network != hip4.Testnet) || !idPattern.MatchString(b.ClientOrderID) {
		return ErrInvalid
	}
	for _, address := range []string{b.Owner, b.Signer} {
		if address != strings.ToLower(address) || hip4.Address(address).Validate() != nil || address == "0x0000000000000000000000000000000000000000" {
			return ErrInvalid
		}
	}
	outcome, err := strconv.ParseUint(b.OutcomeID, 10, 64)
	if err != nil || strconv.FormatUint(outcome, 10) != b.OutcomeID {
		return ErrInvalid
	}
	encoding, err := hip4.EncodeOutcome(hip4.OutcomeID(outcome), hip4.SideIndex(b.Side))
	if err != nil {
		return ErrInvalid
	}
	asset, err := encoding.Asset()
	if err != nil || strconv.FormatUint(uint64(asset), 10) != b.AssetID {
		return ErrInvalid
	}
	if (i.Direction != "buy" && i.Direction != "sell") || (i.TimeInForce != "Alo" && i.TimeInForce != "Ioc" && i.TimeInForce != "Gtc") || i.ExpiresAt.IsZero() {
		return ErrInvalid
	}
	if i.Native != (NativeAuthorization{}) && (!i.Native.Valid() || i.Native.ExpiresAfter != uint64(i.ExpiresAt.UnixMilli()) || b.Provider != "hyperliquid" || b.Owner != b.Signer) {
		return ErrInvalid
	}
	for _, amount := range []hip4.Decimal{i.Price, i.Quantity} {
		if !amountPattern.MatchString(amount.String()) {
			return ErrInvalid
		}
		cmp, err := amount.Cmp("0")
		if err != nil || cmp <= 0 {
			return ErrInvalid
		}
	}
	cmp, err := i.Price.Cmp("1")
	if err != nil || cmp >= 0 {
		return ErrInvalid
	}
	return nil
}

// Notional is an exact estimate, not a fee or spendability assertion.
func (i Intent) Notional() (hip4.Decimal, error) {
	if err := i.Validate(); err != nil {
		return "", err
	}
	return i.Price.Mul(i.Quantity)
}

type State string

const (
	Draft                 State = "draft"
	AwaitingAuthorization State = "awaiting_authorization"
	Authorized            State = "authorized"
	Submitting            State = "submitting"
	Unknown               State = "unknown"
	Open                  State = "open"
	PartiallyFilled       State = "partially_filled"
	Filled                State = "filled"
	CancellationPending   State = "cancellation_pending"
	Cancelled             State = "cancelled"
	Rejected              State = "rejected"
	Expired               State = "expired"
)

type Record struct {
	StatusTime                uint64              `json:"statusTime,string,omitempty"`
	PreparedCancellation      NativeAuthorization `json:"preparedCancellation,omitzero"`
	Mode                      string              `json:"mode"`
	Intent                    Intent              `json:"intent"`
	State                     State               `json:"state"`
	Filled                    hip4.Decimal        `json:"filled"`
	OrderID                   string              `json:"orderId,omitempty"`
	AuthorizationContext      string              `json:"authorizationContext,omitempty"`
	CancellationAuthorization NativeAuthorization `json:"cancellationAuthorization,omitzero"`
}

// Events are simulation or offline native-wire fixture evidence. Signature
// verification belongs to the dedicated adapter, not this reducer. This module
// and its offline modes must not be used to attest actual native execution.
type Event struct {
	StatusTime           uint64              `json:"statusTime,string,omitempty"`
	Kind                 string              `json:"kind"`
	At                   time.Time           `json:"at"`
	Intent               *Intent             `json:"intent,omitempty"`
	Binding              Binding             `json:"binding"`
	State                State               `json:"state,omitempty"`
	Filled               hip4.Decimal        `json:"filled,omitempty"`
	OrderID              string              `json:"orderId,omitempty"`
	AuthorizationContext string              `json:"authorizationContext,omitempty"`
	Native               NativeAuthorization `json:"nativeAuthorization,omitzero"`
}

func reduce(previous *Record, e Event) (Record, error) {
	if e.StatusTime != 0 && e.Kind != "observe" {
		return Record{}, ErrInvalid
	}
	if e.Native != (NativeAuthorization{}) && e.Kind != "cancel" && e.Kind != "prepare_cancel" {
		return Record{}, ErrInvalid
	}
	// Reject irrelevant payload fields so events cannot smuggle signatures or
	// mutate a frozen intent through an unrelated transition.
	if (e.Kind != "observe" && (e.State != "" || e.Filled != "" || e.OrderID != "")) || ((e.Kind != "authorize" && e.Kind != "cancel") && e.AuthorizationContext != "") {
		return Record{}, ErrInvalid
	}
	if e.At.IsZero() {
		return Record{}, ErrInvalid
	}
	if previous == nil {
		if (e.Kind != "create" && e.Kind != "create_native" && e.Kind != "create_testnet_native") || e.Intent == nil || e.Intent.Validate() != nil || e.Binding != e.Intent.Binding || !e.At.Before(e.Intent.ExpiresAt) {
			return Record{}, ErrInvalid
		}
		mode := "simulation"
		if e.Kind == "create_native" || e.Kind == "create_testnet_native" {
			if !e.Intent.Native.Valid() {
				return Record{}, ErrInvalid
			}
			mode = "offline_native"
			if e.Kind == "create_testnet_native" {
				if e.Intent.Binding.Network != hip4.Testnet || e.Intent.Binding.Provider != "hyperliquid" || e.Intent.ApprovalID == "" {
					return Record{}, ErrInvalid
				}
				mode = "testnet_native"
			}
		} else if e.Intent.Native != (NativeAuthorization{}) {
			return Record{}, ErrInvalid
		}
		return Record{Mode: mode, Intent: *e.Intent, State: Draft, Filled: "0"}, nil
	}
	r := *previous
	if e.Binding != r.Intent.Binding {
		return Record{}, ErrBinding
	}
	if e.Intent != nil {
		return Record{}, ErrInvalid
	}
	terminal := r.State == Filled || r.State == Cancelled || r.State == Rejected || r.State == Expired
	if terminal {
		return Record{}, ErrInvalid
	}
	switch e.Kind {
	case "await_authorization":
		if r.State != Draft || !e.At.Before(r.Intent.ExpiresAt) {
			return Record{}, ErrInvalid
		}
		r.State = AwaitingAuthorization
	case "authorize":
		expected := "simulation:user-confirmed"
		if r.Mode == "offline_native" || r.Mode == "testnet_native" {
			expected = "offline:verified:" + r.Intent.Native.Digest
			if r.Mode == "testnet_native" {
				expected = "testnet:verified:" + r.Intent.Native.Digest
			}
		}
		if r.State != AwaitingAuthorization || e.AuthorizationContext != expected || !e.At.Before(r.Intent.ExpiresAt) {
			return Record{}, ErrInvalid
		}
		r.State, r.AuthorizationContext = Authorized, e.AuthorizationContext
	case "dispatch":
		if r.State != Authorized || !e.At.Before(r.Intent.ExpiresAt) {
			return Record{}, ErrInvalid
		}
		r.State = Submitting
	case "unknown":
		if r.State != Submitting && r.State != CancellationPending && r.State != Unknown && !((r.Mode == "offline_native" || r.Mode == "testnet_native") && (r.State == Open || r.State == PartiallyFilled)) {
			return Record{}, ErrInvalid
		}
		r.State = Unknown
	case "prepare_cancel":
		if r.Mode != "testnet_native" || (r.State != Open && r.State != PartiallyFilled) || !e.Native.Valid() || e.Native.ExpiresAfter <= uint64(e.At.UnixMilli()) {
			return Record{}, ErrInvalid
		}
		r.PreparedCancellation = e.Native
	case "cancel":
		expected := "simulation:user-confirmed"
		if r.Mode == "testnet_native" && r.CancellationAuthorization.Valid() {
			return Record{}, ErrDuplicate
		}
		if r.Mode == "offline_native" || r.Mode == "testnet_native" {
			if !e.Native.Valid() || e.Native.ExpiresAfter <= uint64(e.At.UnixMilli()) {
				return Record{}, ErrInvalid
			}
			expected = "offline:verified:" + e.Native.Digest
			if r.Mode == "testnet_native" {
				if r.PreparedCancellation != e.Native {
					return Record{}, ErrInvalid
				}
				expected = "testnet:verified:" + e.Native.Digest
			}
			r.CancellationAuthorization = e.Native
		} else if e.Native != (NativeAuthorization{}) {
			return Record{}, ErrInvalid
		}
		if (r.State != Open && r.State != PartiallyFilled) || e.AuthorizationContext != expected {
			return Record{}, ErrInvalid
		}
		r.State = CancellationPending
	case "expire_before_dispatch":
		if (r.State != Draft && r.State != AwaitingAuthorization && r.State != Authorized) || e.At.Before(r.Intent.ExpiresAt) {
			return Record{}, ErrInvalid
		}
		r.State = Expired
	case "observe":
		if e.StatusTime < r.StatusTime {
			return Record{}, ErrInvalid
		}
		r.StatusTime = e.StatusTime
		if r.State != Submitting && r.State != Unknown && r.State != Open && r.State != PartiallyFilled && r.State != CancellationPending {
			return Record{}, ErrInvalid
		}
		if !amountPattern.MatchString(e.Filled.String()) {
			return Record{}, ErrInvalid
		}
		cmp, err := e.Filled.Cmp(r.Filled)
		if err != nil || cmp < 0 {
			return Record{}, ErrInvalid
		}
		total, err := e.Filled.Cmp(r.Intent.Quantity)
		if err != nil || total > 0 {
			return Record{}, ErrInvalid
		}
		zero, _ := e.Filled.Cmp("0")
		switch e.State {
		case Open:
			if zero != 0 {
				return Record{}, ErrInvalid
			}
		case PartiallyFilled:
			if zero <= 0 || total >= 0 {
				return Record{}, ErrInvalid
			}
		case Filled:
			if total != 0 {
				return Record{}, ErrInvalid
			}
		case Cancelled:
			if total == 0 {
				return Record{}, ErrInvalid
			}
		case Expired:
			if (r.Mode != "offline_native" && r.Mode != "testnet_native") || total == 0 {
				return Record{}, ErrInvalid
			}
		case Rejected:
			if zero != 0 || r.OrderID != "" {
				return Record{}, ErrInvalid
			}
		default:
			return Record{}, ErrInvalid
		}
		if e.State != Rejected {
			oid, err := strconv.ParseUint(e.OrderID, 10, 64)
			if err != nil || oid == 0 || strconv.FormatUint(oid, 10) != e.OrderID {
				return Record{}, ErrInvalid
			}
			if r.OrderID != "" && r.OrderID != e.OrderID {
				return Record{}, ErrBinding
			}
		} else if e.OrderID != "" {
			return Record{}, ErrInvalid
		}
		nextState := e.State
		if r.State == CancellationPending && (e.State == Open || e.State == PartiallyFilled) {
			nextState = CancellationPending
		}
		r.State, r.Filled, r.OrderID = nextState, e.Filled, e.OrderID
	default:
		return Record{}, ErrInvalid
	}
	return r, nil
}
