package hip4

import (
	"bytes"
	"encoding/json"
)

// Deployer reports the observed deployer metadata for a venue.
type Deployer struct {
	// Address is the reported deployer address.
	Address Address `json:"deployer"`
	// Venue is the reported namespace name.
	Venue Venue `json:"venue"`
	// SubDeployers retains optional action/address permission observations, not execution authority.
	SubDeployers Optional[[]SubDeployerEntry] `json:"subDeployers,omitzero"`
}

// UnmarshalJSON decodes the Deployer wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (d *Deployer) UnmarshalJSON(data []byte) error {
	var next Deployer
	if err := decodeDomainObject(data,
		requiredField("deployer", &next.Address),
		requiredField("venue", &next.Venue),
		optionalField("subDeployers", &next.SubDeployers),
	); err != nil {
		return err
	}
	*d = next
	return nil
}

// SubDeployerEntry is a reported [action, addresses] tuple. Action names are
// open-ended, and the report does not establish permission to execute.
type SubDeployerEntry struct {
	// Action retains the action name, including future unknown names.
	Action string
	// Addresses retains the reported addresses for that action.
	Addresses []Address
}

// UnmarshalJSON decodes the SubDeployerEntry wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (s *SubDeployerEntry) UnmarshalJSON(data []byte) error {
	var next SubDeployerEntry
	if err := decodeDomainPair(data, &next.Action, &next.Addresses); err != nil {
		return err
	}
	*s = next
	return nil
}

// MarshalJSON emits the SubDeployerEntry wire representation.
func (s SubDeployerEntry) MarshalJSON() ([]byte, error) {
	addresses := s.Addresses
	if addresses == nil {
		addresses = []Address{}
	}
	for _, address := range addresses {
		if err := address.Validate(); err != nil {
			return nil, modelAt("[1]", err)
		}
	}
	return json.Marshal([2]any{s.Action, addresses})
}

// OutcomeTemplate contains the documented read metadata for a deployment
// template. Role retains future string or object variants as opaque JSON.
type OutcomeTemplate struct {
	// ID is the template identifier text.
	ID string `json:"id"`
	// Role preserves the reported string or object role as opaque JSON.
	Role json.RawMessage `json:"role"`
	// Name retains the reported template display name.
	Name string `json:"name"`
	// Description retains the reported description without interpretation.
	Description string `json:"description"`
	// Keywords retains keyword/hint pairs in wire order.
	Keywords []TemplateKeyword `json:"keywords"`
}

// UnmarshalJSON decodes the OutcomeTemplate wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (template *OutcomeTemplate) UnmarshalJSON(data []byte) error {
	var next OutcomeTemplate
	if err := decodeDomainObject(data,
		requiredField("id", &next.ID),
		requiredField("role", &next.Role),
		requiredField("name", &next.Name),
		requiredField("description", &next.Description),
		requiredField("keywords", &next.Keywords),
	); err != nil {
		return err
	}
	role := bytes.TrimSpace(next.Role)
	if role[0] != '"' && role[0] != '{' {
		return modelError("role", "expected string or object")
	}
	*template = next
	return nil
}

// TemplateKeyword is a [keyword, hint] pair. Hint is preserved as reported.
type TemplateKeyword struct {
	// Name is the keyword name.
	Name string
	// Hint preserves the reported hint text, including unknown hints.
	Hint string
}

// UnmarshalJSON decodes the TemplateKeyword wire representation, rejecting invalid required structure without replacing the receiver on failure.
func (k *TemplateKeyword) UnmarshalJSON(data []byte) error {
	var next TemplateKeyword
	if err := decodeDomainPair(data, &next.Name, &next.Hint); err != nil {
		return err
	}
	*k = next
	return nil
}

// MarshalJSON emits the TemplateKeyword wire representation.
func (k TemplateKeyword) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]string{k.Name, k.Hint})
}
