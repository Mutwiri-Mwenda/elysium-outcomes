package hip4

import (
	"bytes"
	"encoding/json"
	"strings"
)

// SettlementFraction is reported quoted decimal text constrained to [0, 1].
type SettlementFraction Decimal

// String returns the original exact decimal text without normalization.
func (f SettlementFraction) String() string { return string(f) }

// Validate checks exact decimal grammar and the inclusive range [0,1].
func (f SettlementFraction) Validate() error {
	if err := Decimal(f).Validate(); err != nil {
		return err
	}
	value := string(f)
	integer, fraction, _ := strings.Cut(strings.TrimPrefix(value, "-"), ".")
	integer = strings.TrimLeft(integer, "0")
	fractionIsZero := strings.Trim(fraction, "0") == ""
	if (integer == "" && (!strings.HasPrefix(value, "-") || fractionIsZero)) ||
		(integer == "1" && fractionIsZero && !strings.HasPrefix(value, "-")) {
		return nil
	}
	return modelError("", "settlement fraction must be between zero and one")
}

// UnmarshalJSON decodes the SettlementFraction wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (f *SettlementFraction) UnmarshalJSON(data []byte) error {
	var decimal Decimal
	if err := json.Unmarshal(data, &decimal); err != nil {
		return err
	}
	next := SettlementFraction(decimal)
	if err := next.Validate(); err != nil {
		return err
	}
	*f = next
	return nil
}

// MarshalJSON emits the SettlementFraction wire representation.
func (f SettlementFraction) MarshalJSON() ([]byte, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(string(f))
}

// SettlementQuestionRef retains a reported question reference, including
// future variants. A recognized active reference identifies a question only.
type SettlementQuestionRef struct {
	raw    json.RawMessage
	active Optional[QuestionID]
}

// Active returns the identifier from an active question reference.
func (r SettlementQuestionRef) Active() (QuestionID, bool) { return r.active.Get() }

// UnmarshalJSON decodes the SettlementQuestionRef wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (r *SettlementQuestionRef) UnmarshalJSON(data []byte) error {
	var active Optional[QuestionID]
	if err := decodeDomainObject(data, optionalField("active", &active)); err != nil {
		return err
	}
	if active.IsNull() {
		return modelError("active", "null is not allowed")
	}
	*r = SettlementQuestionRef{raw: bytes.Clone(data), active: active}
	return nil
}

// MarshalJSON emits the SettlementQuestionRef wire representation.
func (r SettlementQuestionRef) MarshalJSON() ([]byte, error) {
	if len(r.raw) == 0 {
		return nil, modelError("", "missing settlement question reference")
	}
	return bytes.Clone(r.raw), nil
}

// SettlementQuestion is question metadata attached to a settlement report.
type SettlementQuestion struct {
	// Reference retains the native question reference, including opaque future variants.
	Reference SettlementQuestionRef `json:"question"`
	// Name retains the attached question name.
	Name string `json:"name"`
	// Description retains the attached raw description.
	Description string `json:"description"`
}

// UnmarshalJSON decodes the SettlementQuestion wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (q *SettlementQuestion) UnmarshalJSON(data []byte) error {
	var next SettlementQuestion
	if err := decodeDomainObject(data,
		requiredField("question", &next.Reference),
		requiredField("name", &next.Name),
		requiredField("description", &next.Description),
	); err != nil {
		return err
	}
	*q = next
	return nil
}

// SettledOutcome is a settlement report from the API. Decode nullable
// responses into *SettledOutcome to represent a missing report as nil.
type SettledOutcome struct {
	// Spec retains the historical outcome definition supplied by the report.
	Spec Outcome `json:"spec"`
	// SettleFraction is the reported side-zero fraction in [0,1]; side one is its complement.
	SettleFraction SettlementFraction `json:"settleFraction"`
	// Details retains opaque report details; it is not authenticated payout authority.
	Details string `json:"details"`
	// Question preserves optional attached question information.
	Question Optional[SettlementQuestion] `json:"question,omitzero"`
}

// UnmarshalJSON decodes the SettledOutcome wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (s *SettledOutcome) UnmarshalJSON(data []byte) error {
	var next SettledOutcome
	if err := decodeDomainObject(data,
		requiredField("spec", &next.Spec),
		requiredField("settleFraction", &next.SettleFraction),
		requiredField("details", &next.Details),
		optionalField("question", &next.Question),
	); err != nil {
		return err
	}
	*s = next
	return nil
}
