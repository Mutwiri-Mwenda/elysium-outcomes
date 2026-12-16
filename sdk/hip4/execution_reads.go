package hip4

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// NativeOrder retains native identifiers without passing through float64.
// Unknown venue fields remain ignored; all fields used for reconciliation are required.
type NativeOrder struct {
	Coin      Coin              `json:"coin"`
	Side      string            `json:"side"`
	Price     Decimal           `json:"limitPx"`
	Remaining Decimal           `json:"sz"`
	ID        uint64            `json:"oid"`
	Time      uint64            `json:"timestamp"`
	Original  Optional[Decimal] `json:"origSz,omitzero"`
	ClientID  Optional[string]  `json:"cloid,omitzero"`
}

func (o *NativeOrder) UnmarshalJSON(b []byte) error {
	var n NativeOrder
	if err := decodeDomainObject(b, requiredField("coin", &n.Coin), requiredField("side", &n.Side), requiredField("limitPx", &n.Price), requiredField("sz", &n.Remaining), requiredField("oid", &n.ID), requiredField("timestamp", &n.Time), optionalField("origSz", &n.Original), optionalField("cloid", &n.ClientID)); err != nil {
		return err
	}
	if n.ID == 0 || (n.Side != "A" && n.Side != "B") {
		return modelError("order", "invalid identity or side")
	}
	*o = n
	return nil
}

type NativeOrderStatus struct {
	Status string `json:"status"`
	Order  struct {
		Order     NativeOrder `json:"order"`
		Status    string      `json:"status"`
		Timestamp uint64      `json:"statusTimestamp"`
	} `json:"order"`
}

func (s *NativeOrderStatus) UnmarshalJSON(b []byte) error {
	var n NativeOrderStatus
	var raw json.RawMessage
	if err := decodeDomainObject(b, requiredField("status", &n.Status), optionalField("order", &raw)); err != nil {
		return err
	}
	if n.Status == "unknownOid" {
		if len(raw) != 0 {
			return modelError("order", "unexpected order")
		}
		*s = n
		return nil
	}
	if n.Status != "order" {
		return modelError("status", "unknown response discriminator")
	}
	if err := decodeDomainObject(raw, requiredField("order", &n.Order.Order), requiredField("status", &n.Order.Status), requiredField("statusTimestamp", &n.Order.Timestamp)); err != nil {
		return err
	}
	*s = n
	return nil
}

type NativeFill struct {
	Coin       Coin              `json:"coin"`
	Side       string            `json:"side"`
	Price      Decimal           `json:"px"`
	Quantity   Decimal           `json:"sz"`
	OrderID    uint64            `json:"oid"`
	TradeID    uint64            `json:"tid"`
	Time       uint64            `json:"time"`
	Fee        Decimal           `json:"fee"`
	FeeToken   Coin              `json:"feeToken"`
	BuilderFee Optional[Decimal] `json:"builderFee,omitzero"`
}

func (f *NativeFill) UnmarshalJSON(b []byte) error {
	var n NativeFill
	if err := decodeDomainObject(b, requiredField("coin", &n.Coin), requiredField("side", &n.Side), requiredField("px", &n.Price), requiredField("sz", &n.Quantity), requiredField("oid", &n.OrderID), requiredField("tid", &n.TradeID), requiredField("time", &n.Time), requiredField("fee", &n.Fee), requiredField("feeToken", &n.FeeToken), optionalField("builderFee", &n.BuilderFee)); err != nil {
		return err
	}
	if n.OrderID == 0 || (n.Side != "A" && n.Side != "B") {
		return modelError("fill", "invalid identity or side")
	}
	*f = n
	return nil
}

// Status reads are scoped by the native owner address, never an agent address.
// oid is canonical uint64 text or a lowercase 128-bit cloid.
func (c *Client) NativeOrderStatus(ctx context.Context, owner Address, oid string) (*NativeOrderStatus, error) {
	if err := owner.Validate(); err != nil {
		return nil, err
	}
	var id any
	if validClientID(oid) {
		id = oid
	} else {
		n, e := strconv.ParseUint(oid, 10, 64)
		if e != nil || n == 0 || strconv.FormatUint(n, 10) != oid {
			return nil, fmt.Errorf("invalid native order identifier")
		}
		id = n
	}
	return executeReadInfo[NativeOrderStatus](ctx, c, OperationOrderStatus, struct {
		Type string  `json:"type"`
		User Address `json:"user"`
		ID   any     `json:"oid"`
	}{OperationOrderStatus, owner, id}, false)
}
func validClientID(s string) bool {
	if len(s) != 34 || !strings.HasPrefix(s, "0x") {
		return false
	}
	for _, r := range s[2:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
func (c *Client) NativeOpenOrders(ctx context.Context, owner Address) ([]NativeOrder, error) {
	if err := owner.Validate(); err != nil {
		return nil, err
	}
	rows, err := executeReadInfo[[]NativeOrder](ctx, c, OperationOpenOrders, struct {
		Type string  `json:"type"`
		User Address `json:"user"`
	}{OperationOpenOrders, owner}, false)
	if err != nil {
		return nil, err
	}
	return *rows, nil
}

// NativeUserFills conservatively reserves 121 units BEFORE EVERY attempt:
// base 20 + ceil(2000/20) + one boundary unit. The official userFills response
// cap is 2000. No generic dynamic endpoint, including recentTrades, is enabled.
// This bounded recent window is NOT a complete fill history or absence proof.
// The default 40-unit SDK burst intentionally cannot admit this operation.
// Use one explicitly rebalanced shared limiter for ALL clients sharing egress
// (e.g. sustained 1000/minute + burst 200), not an independent fills budget.
func (c *Client) NativeUserFills(ctx context.Context, owner Address) ([]NativeFill, error) {
	if c == nil || c.transport == nil || ctx == nil {
		return nil, fmt.Errorf("uninitialized fills reader")
	}
	if err := owner.Validate(); err != nil {
		return nil, err
	}
	if err := c.rateLimiter.validate(); err != nil {
		return nil, err
	}
	payload, err := prepareReadPayload(struct {
		Type      string  `json:"type"`
		User      Address `json:"user"`
		Aggregate bool    `json:"aggregateByTime"`
	}{OperationUserFills, owner, false})
	if err != nil {
		return nil, err
	}
	if err := c.rateLimiter.Config().ValidateWeight(121); err != nil {
		return nil, err
	}
	request := &preparedReadRequest{operation: OperationUserFills, payload: payload, weight: 121}
	first := true
	rows, err := executeWithRetry(ctx, c.retryPolicy, c.retryBudget, func(attempt context.Context) (*[]NativeFill, error) {
		reserve := time.Duration(0)
		if !first {
			reserve = c.retryBudget.MinAttemptBudget
		}
		first = false
		return executeAdmittedAttempt[[]NativeFill](attempt, c, request, false, reserve)
	})
	if err != nil {
		return nil, err
	}
	if len(*rows) > 2000 {
		return nil, &DecodeError{Operation: OperationUserFills, Cause: modelError("fills", "documented 2000-row cap exceeded")}
	}
	return *rows, nil
}
