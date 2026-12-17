package hip4

import "context"

// AccountBalances contains the reported balances for the requested account on
// the client's configured source network.
type AccountBalances struct {
	// Network is the configured source network, not an authenticated chain proof.
	Network Network `json:"-"`
	// Address is the native account address supplied to the read.
	Address Address `json:"-"`
	// Balances retains all reported native spot and outcome balance rows.
	Balances []SpotBalance `json:"balances"`
}

// UnmarshalJSON decodes the AccountBalances wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (b *AccountBalances) UnmarshalJSON(data []byte) error {
	var next AccountBalances
	if err := decodeDomainObject(data, requiredField("balances", &next.Balances)); err != nil {
		return err
	}
	*b = next
	return nil
}

// OutcomeSide decodes a balance's canonical outcome token name. Other coin
// names return ok=false. Balance amounts have no bearing on classification.
func (b SpotBalance) OutcomeSide() (OutcomeID, SideIndex, bool) {
	id, side, err := DecodeOutcomeToken(OutcomeToken(b.Coin))
	return id, side, err == nil
}

// SpotBalances reads the account's Hyperliquid spot and outcome balances.
func (c *Client) SpotBalances(ctx context.Context, address Address) (*AccountBalances, error) {
	if err := address.Validate(); err != nil {
		return nil, err
	}
	payload := struct {
		Type string  `json:"type"`
		User Address `json:"user"`
	}{Type: OperationSpotClearinghouseState, User: address}
	balances, err := executeReadInfo[AccountBalances](ctx, c, OperationSpotClearinghouseState, payload, false)
	if err != nil {
		return nil, err
	}
	balances.Network = c.network
	balances.Address = address
	return balances, nil
}
