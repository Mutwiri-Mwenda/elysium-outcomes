package hip4

// SpotBalance is one reported spot or outcome balance entry. Outcome balances
// can omit Token, independently of ordinary spot assets with token index zero.
type SpotBalance struct {
	// Coin is the reported native asset name.
	Coin Coin `json:"coin"`
	// Token retains missing/null/value token-index presence; zero is a valid present index.
	Token Optional[TokenIndex] `json:"token,omitzero"`
	// Total is the exact reported total, without a spendability guarantee.
	Total Decimal `json:"total"`
	// Hold is the exact reported held amount.
	Hold Decimal `json:"hold"`
	// EntryNotional is the exact reported entry notional in its native denomination.
	EntryNotional Decimal `json:"entryNtl"`
}

// UnmarshalJSON decodes the SpotBalance wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (b *SpotBalance) UnmarshalJSON(data []byte) error {
	var next SpotBalance
	if err := decodeDomainObject(data,
		requiredField("coin", &next.Coin),
		optionalField("token", &next.Token),
		requiredField("total", &next.Total),
		requiredField("hold", &next.Hold),
		requiredField("entryNtl", &next.EntryNotional),
	); err != nil {
		return err
	}
	*b = next
	return nil
}
