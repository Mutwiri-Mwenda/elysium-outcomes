package hip4

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"time"
)

// OutcomeKey qualifies an outcome index with the configured source network.
// It does not identify a particular historical version of a definition.
type OutcomeKey struct {
	// Network qualifies the outcome index with a source namespace.
	Network Network `json:"network"`
	// ID is the unencoded outcome index within Network.
	ID OutcomeID `json:"outcome"`
}

// OutcomeSnapshot is the result of one successful outcomeMeta read.
// Network is the client's configured network, including with a custom BaseURL.
// RetrievedAt is a local observation time. Each read owns its own data.
type OutcomeSnapshot struct {
	// Network is the configured source network, including with a custom origin.
	Network Network `json:"network"`
	// BaseURL is the configured HTTP source origin.
	BaseURL string `json:"baseURL"`
	// RetrievedAt is local successful retrieval time, not authoritative market time or historical capture time.
	RetrievedAt time.Time `json:"retrievedAt"`
	// Metadata contains this read's decoded metadata; RawJSON retains an independent captured copy.
	Metadata OutcomeMetadata `json:"metadata"`
	raw      json.RawMessage
}

type outcomeMetadataResponse struct {
	metadata OutcomeMetadata
	raw      json.RawMessage
}

func (r *outcomeMetadataResponse) UnmarshalJSON(data []byte) error {
	var metadata OutcomeMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return err
	}
	*r = outcomeMetadataResponse{metadata: metadata, raw: bytes.Clone(data)}
	return nil
}

// OutcomeMeta retrieves and validates a metadata snapshot. Invalid response
// models are reported as decoding failures through the existing read pipeline.
func (c *Client) OutcomeMeta(ctx context.Context) (*OutcomeSnapshot, error) {
	payload := struct {
		Type string `json:"type"`
	}{Type: OperationOutcomeMeta}
	response, err := executeReadInfo[outcomeMetadataResponse](ctx, c, OperationOutcomeMeta, payload, false)
	if err != nil {
		return nil, err
	}
	return &OutcomeSnapshot{
		Network: c.network, BaseURL: c.baseURL, RetrievedAt: time.Now().UTC(),
		Metadata: response.metadata, raw: response.raw,
	}, nil
}

// RawJSON returns an owned copy of the observed JSON value, including unknown
// fields. Edits to the decoded Metadata do not change this captured value.
func (s OutcomeSnapshot) RawJSON() json.RawMessage { return bytes.Clone(s.raw) }

// FindOutcome scans the snapshot. The returned value shares slice storage
// with Metadata.
func (s OutcomeSnapshot) FindOutcome(id OutcomeID) (Outcome, bool) {
	for _, outcome := range s.Metadata.Outcomes {
		if outcome.ID == id {
			return outcome, true
		}
	}
	return Outcome{}, false
}

// FindQuestion scans the snapshot. The returned value shares slice storage
// with Metadata.
func (s OutcomeSnapshot) FindQuestion(id QuestionID) (Question, bool) {
	questions, _ := s.Metadata.Questions.Get()
	for _, question := range questions {
		if question.ID == id {
			return question, true
		}
	}
	return Question{}, false
}

// QuestionRole identifies the source list or field of a reported reference.
type QuestionRole string

const (
	// QuestionNamed marks a reference from the named outcome list.
	QuestionNamed QuestionRole = "named"
	// QuestionFallback marks the question fallback reference.
	QuestionFallback QuestionRole = "fallback"
	// QuestionSettledNamed marks a reference from the settled named outcome list.
	QuestionSettledNamed QuestionRole = "settledNamed"
)

// OutcomeQuestionLink is an observed reference from a question to the
// outcome passed to QuestionLinks.
type OutcomeQuestionLink struct {
	// Question identifies the referencing question.
	Question QuestionID
	// Role identifies the list or fallback field containing the reference.
	Role QuestionRole
}

// QuestionLinks scans all reported questions, including historical references
// whose outcome definition is absent. A lack of links conveys no lifecycle state.
func (s OutcomeSnapshot) QuestionLinks(id OutcomeID) []OutcomeQuestionLink {
	questions, _ := s.Metadata.Questions.Get()
	var links []OutcomeQuestionLink
	for _, q := range questions {
		if fallback, ok := q.FallbackOutcome.Get(); ok && fallback == id {
			links = append(links, OutcomeQuestionLink{q.ID, QuestionFallback})
		}
		if named, _ := q.NamedOutcomes.Get(); slices.Contains(named, id) {
			links = append(links, OutcomeQuestionLink{q.ID, QuestionNamed})
		}
		if settled, _ := q.SettledNamedOutcomes.Get(); slices.Contains(settled, id) {
			links = append(links, OutcomeQuestionLink{q.ID, QuestionSettledNamed})
		}
	}
	return links
}
