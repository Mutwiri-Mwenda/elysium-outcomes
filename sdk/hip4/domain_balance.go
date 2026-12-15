package hip4

// SpotBalance is one reported spot or outcome balance entry. Outcome balances
// can omit Token, independently of ordinary spot assets with token index zero.
type SpotBalance struct {
	Coin          Coin                 `json:"coin"`
	Token         Optional[TokenIndex] `json:"token,omitzero"`
	Total         Decimal              `json:"total"`
	Hold          Decimal              `json:"hold"`
	EntryNotional Decimal              `json:"entryNtl"`
}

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
