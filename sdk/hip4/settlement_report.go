package hip4

import "context"

// OutcomeSettlementReport contains an unauthenticated Hyperliquid API report
// with its source network. Report.Spec is the historical definition.
type OutcomeSettlementReport struct {
	// Network is the configured source network.
	Network Network `json:"network"`
	// Report contains the historical HTTP settlement observation, not a payout instruction.
	Report SettledOutcome `json:"report"`
}

// OutcomeSettlement retrieves a historical report. A null response returns
// nil, nil and leaves the outcome's lifecycle state unknown.
func (c *Client) OutcomeSettlement(ctx context.Context, id OutcomeID) (*OutcomeSettlementReport, error) {
	payload := struct {
		Type    string    `json:"type"`
		Outcome OutcomeID `json:"outcome"`
	}{Type: OperationSettledOutcome, Outcome: id}
	report, err := executeReadInfo[SettledOutcome](ctx, c, OperationSettledOutcome, payload, true)
	if err != nil || report == nil {
		return nil, err
	}
	if report.Spec.ID != id {
		return nil, &DecodeError{Operation: OperationSettledOutcome, Cause: modelError("spec.outcome", "does not match requested outcome")}
	}
	return &OutcomeSettlementReport{Network: c.network, Report: *report}, nil
}
