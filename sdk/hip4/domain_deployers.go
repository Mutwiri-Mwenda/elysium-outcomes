package hip4

import (
	"bytes"
	"encoding/json"
)

// Deployer reports the observed deployer metadata for a venue.
type Deployer struct {
	Address      Address                      `json:"deployer"`
	Venue        Venue                        `json:"venue"`
	SubDeployers Optional[[]SubDeployerEntry] `json:"subDeployers,omitzero"`
}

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
	Action    string
	Addresses []Address
}

func (s *SubDeployerEntry) UnmarshalJSON(data []byte) error {
	var next SubDeployerEntry
	if err := decodeDomainPair(data, &next.Action, &next.Addresses); err != nil {
		return err
	}
	*s = next
	return nil
}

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
	ID          string            `json:"id"`
	Role        json.RawMessage   `json:"role"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Keywords    []TemplateKeyword `json:"keywords"`
}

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
	Name string
	Hint string
}

func (k *TemplateKeyword) UnmarshalJSON(data []byte) error {
	var next TemplateKeyword
	if err := decodeDomainPair(data, &next.Name, &next.Hint); err != nil {
		return err
	}
	*k = next
	return nil
}

func (k TemplateKeyword) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]string{k.Name, k.Hint})
}
