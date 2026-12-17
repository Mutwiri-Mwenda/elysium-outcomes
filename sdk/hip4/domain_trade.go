package hip4

// OutcomeTrade is a record from the recentTrades wire format. Supply network
// provenance separately when decoding captures. Side retains the reported
// aggressing-side code, including unknown values. Hash can repeat across trades.
type OutcomeTrade struct {
	// Coin is the reported outcome spot coin.
	Coin Coin `json:"coin"`
	// Side retains the aggressing-side code without rejecting future values.
	Side string `json:"side"`
	// Price is exact reported price text.
	Price Decimal `json:"px"`
	// Quantity is exact reported base quantity text.
	Quantity Decimal `json:"sz"`
	// Time retains the unsigned native wire timestamp.
	Time uint64 `json:"time"`
	// Hash is the reported hash; repeated hashes do not imply duplicate trades.
	Hash string `json:"hash"`
	// ID is the unsigned native trade identifier.
	ID uint64 `json:"tid"`
	// Users preserves optional participant-address observations.
	Users Optional[[]Address] `json:"users,omitzero"`
}

// UnmarshalJSON decodes the OutcomeTrade wire representation, rejecting invalid required structure without replacing the receiver on failure.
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
