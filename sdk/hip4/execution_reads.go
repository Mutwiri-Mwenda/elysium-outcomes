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
	// Coin identifies the venue asset.
	Coin Coin `json:"coin"`
	// Side is the native A (ask) or B (bid) discriminator.
	Side string `json:"side"`
	// Price retains the exact decimal venue price.
	Price Decimal `json:"limitPx"`
	// Remaining is the unfilled order quantity.
	Remaining Decimal `json:"sz"`
	// ID is the native order identifier.
	ID uint64 `json:"oid"`
	// Time is the venue timestamp in milliseconds.
	Time uint64 `json:"timestamp"`
	// Original contains the original size when supplied.
	Original Optional[Decimal] `json:"origSz,omitzero"`
	// ClientID contains the optional client order identifier.
	ClientID Optional[string] `json:"cloid,omitzero"`
}

// UnmarshalJSON validates required native order fields.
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

// NativeOrderStatus retains the venue status and optional order details.
type NativeOrderStatus struct {
	// Status retains the native status discriminator.
	Status string `json:"status"`
	// Order contains the venue order record.
	Order struct {
		// Order contains the venue order record.
		Order NativeOrder `json:"order"`
		// Status retains the native status discriminator.
		Status string `json:"status"`
		// Timestamp is the status timestamp in milliseconds.
		Timestamp uint64 `json:"statusTimestamp"`
	} `json:"order"`
}

// UnmarshalJSON validates the native status response discriminator.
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

// NativeFill retains exact quantities and identifiers used in reconciliation.
type NativeFill struct {
	// Coin identifies the venue asset.
	Coin Coin `json:"coin"`
	// Side is the native A (ask) or B (bid) discriminator.
	Side string `json:"side"`
	// Price retains the exact decimal venue price.
	Price Decimal `json:"px"`
	// Quantity is the exact filled size.
	Quantity Decimal `json:"sz"`
	// OrderID identifies the filled order.
	OrderID uint64 `json:"oid"`
	// TradeID identifies the venue trade.
	TradeID uint64 `json:"tid"`
	// Time is the venue timestamp in milliseconds.
	Time uint64 `json:"time"`
	// Fee is the exact reported fee.
	Fee Decimal `json:"fee"`
	// FeeToken identifies the fee denomination.
	FeeToken Coin `json:"feeToken"`
	// StartPosition retains the optional native pre-fill quantity for continuity checks.
	StartPosition Optional[Decimal] `json:"startPosition,omitzero"`
	// ClosedPnL retains the optional venue-reported gross realized amount.
	ClosedPnL Optional[Decimal] `json:"closedPnl,omitzero"`
	// Crossed reports taker participation when supplied.
	Crossed Optional[bool] `json:"crossed,omitzero"`
	// BuilderFee contains the optional reported builder fee.
	BuilderFee Optional[Decimal] `json:"builderFee,omitzero"`
}

// UnmarshalJSON validates required native fill fields.
func (f *NativeFill) UnmarshalJSON(b []byte) error {
	var n NativeFill
	if err := decodeDomainObject(b, requiredField("coin", &n.Coin), requiredField("side", &n.Side), requiredField("px", &n.Price), requiredField("sz", &n.Quantity), requiredField("oid", &n.OrderID), requiredField("tid", &n.TradeID), requiredField("time", &n.Time), requiredField("fee", &n.Fee), requiredField("feeToken", &n.FeeToken), optionalField("crossed", &n.Crossed), optionalField("builderFee", &n.BuilderFee),
		optionalField("startPosition", &n.StartPosition), optionalField("closedPnl", &n.ClosedPnL)); err != nil {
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

// NativeOpenOrders reads open orders for the native owner address.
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
	return c.fillPage(ctx, owner, OperationUserFills, 0, 0)
}

// NativeUserFillsByTime reads one inclusive millisecond range, subject to
// the same 121-unit admission and 2,000-row cap as NativeUserFills.
func (c *Client) NativeUserFillsByTime(ctx context.Context, owner Address, start, end uint64) ([]NativeFill, error) {
	if start > end || end == 0 {
		return nil, modelError("fills", "invalid time range")
	}
	return c.fillPage(ctx, owner, OperationUserFillsByTime, start, end)
}

func (c *Client) fillPage(ctx context.Context, owner Address, op string, start, end uint64) ([]NativeFill, error) {
	if c == nil || c.transport == nil || ctx == nil {
		return nil, fmt.Errorf("uninitialized fills reader")
	}
	if err := owner.Validate(); err != nil {
		return nil, err
	}
	if err := c.rateLimiter.validate(); err != nil {
		return nil, err
	}
	var from *uint64
	if op == OperationUserFillsByTime {
		from = &start
	}
	payload, err := prepareReadPayload(struct {
		Type      string  `json:"type"`
		User      Address `json:"user"`
		Aggregate bool    `json:"aggregateByTime"`
		Start     *uint64 `json:"startTime,omitempty"`
		End       uint64  `json:"endTime,omitempty"`
	}{op, owner, false, from, end})
	if err != nil {
		return nil, err
	}
	if err := c.rateLimiter.Config().ValidateWeight(121); err != nil {
		return nil, err
	}
	request := &preparedReadRequest{operation: op, payload: payload, weight: 121}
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
		return nil, &DecodeError{Operation: op, Cause: modelError("fills", "documented 2000-row cap exceeded")}
	}
	return *rows, nil
}

// NativeAccountRole reads the native owner role through shared admission.
// The documented cost is 60 units, requiring a rebalanced limiter whose burst
// admits 60; the default 40-unit burst fails closed.
func (c *Client) NativeAccountRole(ctx context.Context, owner Address) (string, error) {
	if err := owner.Validate(); err != nil {
		return "", err
	}
	result, err := executeReadInfo[struct {
		Role string `json:"role"`
	}](ctx, c, OperationUserRole, struct {
		Type string  `json:"type"`
		User Address `json:"user"`
	}{OperationUserRole, owner}, false)
	if err != nil {
		return "", err
	}
	if result.Role == "" {
		return "", modelError("role", "missing native account role")
	}
	return result.Role, nil
}

// NativeAccountAbstraction reads the owner's native balance mode through shared admission.
func (c *Client) NativeAccountAbstraction(ctx context.Context, owner Address) (string, error) {
	if err := owner.Validate(); err != nil {
		return "", err
	}
	mode, err := executeReadInfo[string](ctx, c, OperationUserAbstraction, struct {
		Type string  `json:"type"`
		User Address `json:"user"`
	}{OperationUserAbstraction, owner}, false)
	if err != nil {
		return "", err
	}
	return *mode, nil
}
