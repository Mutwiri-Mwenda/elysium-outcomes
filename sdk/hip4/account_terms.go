package hip4

import "context"

// FeeRates retains the native fractional spot rates. No outcome tariff is inferred.
type FeeRates struct {
	// Maker is the spot add rate, which can be negative.
	Maker Decimal `json:"userSpotAddRate"`
	// Taker is the spot cross rate.
	Taker Decimal `json:"userSpotCrossRate"`
	// Discount is the reported active referral discount.
	Discount Decimal `json:"activeReferralDiscount"`
}

// Referral retains only public attribution and reported USDC totals.
type Referral struct {
	// ReferredBy is absent when there is no reported referrer.
	ReferredBy *struct {
		// Referrer is the referring account address.
		Referrer Address `json:"referrer"`
	} `json:"referredBy"`
	// Unclaimed is the reported USDC reward balance.
	Unclaimed Decimal `json:"unclaimedRewards"`
	// Builder is the reported USDC builder rewards total.
	Builder Decimal `json:"builderRewards"`
}

// UnmarshalJSON accepts only unambiguous native rate fields.
func (f *FeeRates) UnmarshalJSON(b []byte) error {
	var v FeeRates
	if err := decodeDomainObject(b, requiredField("userSpotAddRate", &v.Maker), requiredField("userSpotCrossRate", &v.Taker), requiredField("activeReferralDiscount", &v.Discount)); err != nil {
		return err
	}
	*f = v
	return nil
}

// UnmarshalJSON keeps the reported attribution separate from any eligibility.
func (r *Referral) UnmarshalJSON(b []byte) error {
	var v Referral
	if err := decodeDomainObject(b, optionalField("referredBy", &v.ReferredBy), requiredField("unclaimedRewards", &v.Unclaimed), requiredField("builderRewards", &v.Builder)); err != nil {
		return err
	}
	if v.ReferredBy != nil && v.ReferredBy.Referrer.Validate() != nil {
		return modelError("referral", "incomplete attribution")
	}
	*r = v
	return nil
}

type termsRequest struct {
	Type string  `json:"type"`
	User Address `json:"user"`
}

// NativeFees reads the selected account's rates via the shared limiter.
func (c *Client) NativeFees(ctx context.Context, owner Address) (*FeeRates, error) {
	if err := owner.Validate(); err != nil {
		return nil, err
	}
	return executeReadInfo[FeeRates](ctx, c, OperationUserFees, termsRequest{OperationUserFees, owner}, false)
}

// NativeReferral reads attribution without retaining codes or lists of referees.
func (c *Client) NativeReferral(ctx context.Context, owner Address) (*Referral, error) {
	if err := owner.Validate(); err != nil {
		return nil, err
	}
	return executeReadInfo[Referral](ctx, c, OperationReferral, termsRequest{OperationReferral, owner}, false)
}
