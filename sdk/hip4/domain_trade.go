package hip4

// OutcomeTrade is a record from the recentTrades wire format. Supply network
// provenance separately when decoding captures. Side retains the reported
// aggressing-side code, including unknown values. Hash can repeat across trades.
type OutcomeTrade struct {
	Coin     Coin                `json:"coin"`
	Side     string              `json:"side"`
	Price    Decimal             `json:"px"`
	Quantity Decimal             `json:"sz"`
	Time     uint64              `json:"time"`
	Hash     string              `json:"hash"`
	ID       uint64              `json:"tid"`
	Users    Optional[[]Address] `json:"users,omitzero"`
}

func (t *OutcomeTrade) UnmarshalJSON(data []byte) error {
	var next OutcomeTrade
	if err := decodeDomainObject(data, requiredField("coin", &next.Coin),
		requiredField("side", &next.Side), requiredField("px", &next.Price),
		requiredField("sz", &next.Quantity), requiredField("time", &next.Time),
		requiredField("hash", &next.Hash), requiredField("tid", &next.ID),
		optionalField("users", &next.Users)); err != nil {
		return err
	}
	if _, _, err := DecodeOutcomeCoin(next.Coin); err != nil {
		return modelError("coin", "expected outcome coin")
	}
	*t = next
	return nil
}
