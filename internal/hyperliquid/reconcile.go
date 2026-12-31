package hyperliquid

import (
	"context"
	"strconv"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/execution"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

type StatusReader interface {
	Network() hip4.Network
	NativeOrderStatus(context.Context, hip4.Address, string) (*hip4.NativeOrderStatus, error)
}

// Reconcile uses the ORIGINAL network, native owner and cloid, and accepts only
// an identity/side/price/quantity matching native order. HTTP status observations
// are not cryptographic state proofs. The journal remains offline_native.
func (a *Adapter) Reconcile(ctx context.Context, reader StatusReader, id string, now time.Time) (execution.Record, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if (!a.fixture && !a.liveTestnet) || a.journal == nil || reader == nil {
		return execution.Record{}, ErrDisabled
	}
	r, e := a.journal.Get(id)
	if e != nil {
		return r, e
	}
	if !a.acceptsMode(r.Mode) || r.Intent.Binding.Provider != "hyperliquid" || reader.Network() != r.Intent.Binding.Network {
		return r, ErrAuthorization
	}
	switch r.State {
	case execution.Submitting, execution.Unknown, execution.Open, execution.PartiallyFilled, execution.CancellationPending:
	default:
		return r, execution.ErrInvalid
	}
	status, e := reader.NativeOrderStatus(ctx, hip4.Address(r.Intent.Binding.Owner), r.Intent.Binding.ClientOrderID)
	if e != nil || status == nil || status.Status == "unknownOid" {
		return a.unknown(r, now)
	}
	if status.Status != "order" {
		return a.unknown(r, now)
	}
	order := status.Order.Order
	encoding, _ := strconv.ParseUint(r.Intent.Binding.OutcomeID, 10, 64)
	enc, e := hip4.EncodeOutcome(hip4.OutcomeID(encoding), hip4.SideIndex(r.Intent.Binding.Side))
	if e != nil {
		return r, ErrAuthorization
	}
	coin, _ := enc.Coin()
	cloid, hasClient := order.ClientID.Get()
	original, hasSize := order.Original.Get()
	side := "A"
	if r.Intent.Direction == "buy" {
		side = "B"
	}
	samePrice, e := order.Price.Cmp(r.Intent.Price)
	if e != nil || samePrice != 0 || order.ID == 0 || order.Coin != coin || order.Side != side || !hasClient || cloid != r.Intent.Binding.ClientOrderID || !hasSize || (r.OrderID != "" && r.OrderID != strconv.FormatUint(order.ID, 10)) {
		return r, ErrAuthorization
	}
	cmp, e := original.Cmp(r.Intent.Quantity)
	if e != nil || cmp != 0 {
		return r, ErrAuthorization
	}
	cmp, e = order.Remaining.Cmp("0")
	if e != nil || cmp < 0 {
		return r, ErrResponse
	}
	cmp, e = order.Remaining.Cmp(original)
	if e != nil || cmp > 0 {
		return r, ErrResponse
	}
	cumulative, e := original.Sub(order.Remaining)
	if e != nil {
		return r, ErrResponse
	}
	event := execution.Event{StatusTime: status.Order.Timestamp, Kind: "observe", At: now, Binding: r.Intent.Binding, OrderID: strconv.FormatUint(order.ID, 10), Filled: cumulative}
	switch status.Order.Status {
	case "open":
		event.State = execution.Open
		cmp, _ := cumulative.Cmp("0")
		if cmp > 0 {
			event.State = execution.PartiallyFilled
		}
		cmp, _ = cumulative.Cmp(original)
		if cmp == 0 {
			return r, ErrResponse
		}
	case "filled":
		cmp, _ := order.Remaining.Cmp("0")
		if cmp != 0 {
			return r, ErrResponse
		}
		event.State = execution.Filled
	case "canceled", "scheduledCancel", "marginCanceled", "vaultWithdrawalCanceled", "openInterestCapCanceled", "selfTradeCanceled", "reduceOnlyCanceled", "siblingFilledCanceled", "delistedCanceled", "liquidatedCanceled":
		event.State = execution.Cancelled
	case "rejected", "tickRejected", "minTradeNtlRejected", "perpMarginRejected", "reduceOnlyRejected", "badAloPxRejected", "iocCancelRejected", "badTriggerPxRejected", "marketOrderNoLiquidityRejected", "positionIncreaseAtOpenInterestCapRejected", "positionFlipAtOpenInterestCapRejected", "tooAggressiveAtOpenInterestCapRejected", "openInterestIncreaseRejected", "insufficientSpotBalanceRejected", "oracleRejected", "perpMaxPositionRejected":
		// A rejection cannot erase an apparent fill. Preserve the journal
		// until the original venue provides consistent evidence.
		if cmp, err := cumulative.Cmp("0"); err != nil || cmp != 0 {
			return r, ErrResponse
		}
		event.State = execution.Rejected
		event.OrderID = ""
		event.Filled = "0"
	default:
		return a.unknown(r, now) // unknown future status never means failure
	}
	next, e := a.journal.Apply(event)
	if e != nil {
		return r, e
	}
	return next, nil
}

// MatchFills validates a bounded recent-fill window against the native binding.
// Missing fills never establish zero execution or complete historical coverage.
// Trade IDs are deduplicated by owner-scoped oid/tid; conflicting duplicates fail.
func MatchFills(r execution.Record, network hip4.Network, owner hip4.Address, rows []hip4.NativeFill) (hip4.Decimal, error) {
	if (r.Mode != "offline_native" && r.Mode != "testnet_native") || r.Intent.Binding.Provider != "hyperliquid" || (r.Intent.Direction != "buy" && r.Intent.Direction != "sell") || network != r.Intent.Binding.Network || string(owner) != r.Intent.Binding.Owner || r.OrderID == "" {
		return "", ErrAuthorization
	}
	oid, e := strconv.ParseUint(r.OrderID, 10, 64)
	if e != nil || oid == 0 || strconv.FormatUint(oid, 10) != r.OrderID {
		return "", ErrAuthorization
	}
	outcome, err := strconv.ParseUint(r.Intent.Binding.OutcomeID, 10, 64)
	if err != nil {
		return "", ErrAuthorization
	}
	enc, e := hip4.EncodeOutcome(hip4.OutcomeID(outcome), hip4.SideIndex(r.Intent.Binding.Side))
	if e != nil {
		return "", ErrAuthorization
	}
	coin, _ := enc.Coin()
	side := "A"
	if r.Intent.Direction == "buy" {
		side = "B"
	}
	seen := map[uint64]hip4.NativeFill{}
	sum := hip4.Decimal("0")
	for _, row := range rows {
		if row.OrderID != oid {
			continue
		}
		if row.Coin != coin || row.Side != side {
			return "", ErrAuthorization
		}
		if previous, ok := seen[row.TradeID]; ok {
			if previous != row {
				return "", ErrResponse
			}
			continue
		}
		seen[row.TradeID] = row
		cmp, e := row.Quantity.Cmp("0")
		if e != nil || cmp <= 0 {
			return "", ErrResponse
		}
		positive, err := row.Price.Cmp("0")
		if err != nil || positive <= 0 {
			return "", ErrResponse
		}
		cmp, e = row.Price.Cmp(r.Intent.Price)
		if e != nil || (r.Intent.Direction == "buy" && cmp > 0) || (r.Intent.Direction == "sell" && cmp < 0) {
			return "", ErrResponse
		}
		sum, e = sum.Add(row.Quantity)
		if e != nil {
			return "", ErrResponse
		}
	}
	cmp, e := sum.Cmp(r.Intent.Quantity)
	if e != nil || cmp > 0 {
		return "", ErrResponse
	}
	return sum, nil
}
