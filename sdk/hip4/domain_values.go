package hip4

import (
	"encoding/json"
	"strings"
)

// OutcomeID and QuestionID store numeric indices without applying encoding rules.
type OutcomeID uint64

// QuestionID is an unencoded question index in a source network.
type QuestionID uint64

// AssetID is an encoded asset identifier. Outcome encoding is handled separately.
type AssetID uint64

// TokenIndex is the numeric spot token index, distinct from an opaque TokenID.
type TokenIndex uint64

// TokenID is opaque token-identifier text, distinct from a numeric TokenIndex.
type TokenID string

// Coin is the wire asset name, including any protocol prefix.
type Coin string

// Venue is a reported outcome deployer venue name.
type Venue string

// SideIndex identifies position in an outcome's side specifications.
type SideIndex uint8

const (
	// Side0 selects the first reported side specification; its label is not assumed to be Yes.
	Side0 SideIndex = 0
	// Side1 selects the second reported side specification; its label is not assumed to be No.
	Side1 SideIndex = 1
)

// Validate accepts only positional side zero or one.
func (s SideIndex) Validate() error {
	if s > Side1 {
		return modelError("", "expected side index zero or one")
	}
	return nil
}

// UnmarshalJSON decodes the SideIndex wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (s *SideIndex) UnmarshalJSON(data []byte) error {
	var index uint8
	if isJSONNull(data) || json.Unmarshal(data, &index) != nil {
		return modelError("", "expected side index zero or one")
	}
	next := SideIndex(index)
	if err := next.Validate(); err != nil {
		return err
	}
	*s = next
	return nil
}

// MarshalJSON emits the SideIndex wire representation.
func (s SideIndex) MarshalJSON() ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(uint8(s))
}

// UnmarshalJSON decodes the OutcomeID wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (id *OutcomeID) UnmarshalJSON(data []byte) error { return decodeDomainIndex(data, id) }

// UnmarshalJSON decodes the QuestionID wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (id *QuestionID) UnmarshalJSON(data []byte) error { return decodeDomainIndex(data, id) }

// UnmarshalJSON decodes the AssetID wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (id *AssetID) UnmarshalJSON(data []byte) error { return decodeDomainIndex(data, id) }

// UnmarshalJSON decodes the TokenIndex wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (id *TokenIndex) UnmarshalJSON(data []byte) error { return decodeDomainIndex(data, id) }

func decodeDomainIndex[T ~uint64](data []byte, result *T) error {
	var index uint64
	if isJSONNull(data) || json.Unmarshal(data, &index) != nil {
		return modelError("", "expected unsigned 64-bit integer")
	}
	*result = T(index)
	return nil
}

// Decimal is exact signed fixed-point text. It retains leading and trailing
// zeros and imposes no universal scale. Its empty zero value is invalid.
type Decimal string

// String returns the original exact decimal text without normalization.
func (d Decimal) String() string { return string(d) }

// MaxDecimalDigits bounds coefficient digits as an SDK resource policy.
const MaxDecimalDigits = 8192

// Validate checks bounded ASCII fixed-point text; it does not establish protocol tick or lot precision.
func (d Decimal) Validate() error {
	if len(d) > MaxDecimalDigits+2 {
		return modelError("", "decimal exceeds SDK digit limit")
	}

	integer, fraction, dot := strings.Cut(strings.TrimPrefix(string(d), "-"), ".")
	if len(integer)+len(fraction) > MaxDecimalDigits {
		return modelError("", "decimal exceeds SDK digit limit")
	}
	if !isDecimalDigits(integer) || (dot && !isDecimalDigits(fraction)) {
		return modelError("", "expected fixed-point decimal text")
	}
	return nil
}

// UnmarshalJSON decodes the Decimal wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (d *Decimal) UnmarshalJSON(data []byte) error {
	if len(data) > 6*(MaxDecimalDigits+2)+2 {
		return modelError("", "encoded decimal exceeds SDK size limit")
	}

	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return modelError("", "expected quoted decimal")
	}
	parsed := Decimal(value)
	if err := parsed.Validate(); err != nil {
		return err
	}
	*d = parsed
	return nil
}

// MarshalJSON emits the Decimal wire representation.
func (d Decimal) MarshalJSON() ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(string(d))
}

// Address is reported hexadecimal address text. Case is retained as received.
type Address string

// Validate requires 0x-prefixed 20-byte hexadecimal text without changing case.
func (a Address) Validate() error {
	if len(a) != 42 || !strings.HasPrefix(string(a), "0x") {
		return modelError("", "expected 20-byte hexadecimal address")
	}
	for i := 2; i < len(a); i++ {
		b := a[i]
		if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F') {
			return modelError("", "expected 20-byte hexadecimal address")
		}
	}
	return nil
}

// UnmarshalJSON decodes the Address wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (a *Address) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return modelError("", "expected address string")
	}
	address := Address(value)
	if err := address.Validate(); err != nil {
		return err
	}
	*a = address
	return nil
}
