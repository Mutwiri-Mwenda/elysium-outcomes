package hip4

// OutcomeSide is the label at its index in an outcome's side specifications.
type OutcomeSide struct {
	Name string `json:"name"`
}

func (s *OutcomeSide) UnmarshalJSON(data []byte) error {
	var next OutcomeSide
	if err := decodeDomainObject(data, requiredField("name", &next.Name)); err != nil {
		return err
	}
	*s = next
	return nil
}

// Outcome describes a reported outcome definition. Text is kept in its
// original wire form, including template names, placeholders, and descriptions.
type Outcome struct {
	ID               OutcomeID         `json:"outcome"`
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	SideSpecs        []OutcomeSide     `json:"sideSpecs"`
	QuoteToken       Optional[Coin]    `json:"quoteToken,omitzero"`
	Venue            Optional[Venue]   `json:"venue,omitzero"`
	DeployerFeeScale Optional[Decimal] `json:"deployerFeeScale,omitzero"`
}

// Side returns the metadata label for a supported positional side index.
func (o Outcome) Side(index SideIndex) (OutcomeSide, bool) {
	if index > Side1 || int(index) >= len(o.SideSpecs) {
		return OutcomeSide{}, false
	}
	return o.SideSpecs[index], true
}

// Validate checks the two-side shape and any provided fee-scale representation.
func (o Outcome) Validate() error {
	if len(o.SideSpecs) != 2 {
		return modelError("sideSpecs", "expected exactly two sides")
	}
	if scale, ok := o.DeployerFeeScale.Get(); ok {
		if err := scale.Validate(); err != nil {
			return modelAt("deployerFeeScale", err)
		}
	}
	return nil
}

func (o *Outcome) UnmarshalJSON(data []byte) error {
	var next Outcome
	if err := decodeDomainObject(data,
		requiredField("outcome", &next.ID),
		requiredField("name", &next.Name),
		requiredField("description", &next.Description),
		requiredField("sideSpecs", &next.SideSpecs),
		optionalField("quoteToken", &next.QuoteToken),
		optionalField("venue", &next.Venue),
		optionalField("deployerFeeScale", &next.DeployerFeeScale),
	); err != nil {
		return err
	}
	if err := next.Validate(); err != nil {
		return err
	}
	*o = next
	return nil
}

// Question describes a group of reported outcome references. Even a valid
// historical reference may have no matching definition in the snapshot.
type Question struct {
	ID                   QuestionID            `json:"question"`
	Name                 string                `json:"name"`
	Description          string                `json:"description"`
	FallbackOutcome      Optional[OutcomeID]   `json:"fallbackOutcome,omitzero"`
	NamedOutcomes        Optional[[]OutcomeID] `json:"namedOutcomes,omitzero"`
	SettledNamedOutcomes Optional[[]OutcomeID] `json:"settledNamedOutcomes,omitzero"`
}

// Validate checks for duplicate references within each named outcome list.
func (q Question) Validate() error {
	if ids, ok := q.NamedOutcomes.Get(); ok && hasDuplicate(ids) {
		return modelError("namedOutcomes", "duplicate outcome identifier")
	}
	if ids, ok := q.SettledNamedOutcomes.Get(); ok && hasDuplicate(ids) {
		return modelError("settledNamedOutcomes", "duplicate outcome identifier")
	}
	return nil
}

func (q *Question) UnmarshalJSON(data []byte) error {
	var next Question
	if err := decodeDomainObject(data,
		requiredField("question", &next.ID),
		requiredField("name", &next.Name),
		requiredField("description", &next.Description),
		optionalField("fallbackOutcome", &next.FallbackOutcome),
		optionalField("namedOutcomes", &next.NamedOutcomes),
		optionalField("settledNamedOutcomes", &next.SettledNamedOutcomes),
	); err != nil {
		return err
	}
	if err := next.Validate(); err != nil {
		return err
	}
	*q = next
	return nil
}

// OutcomeMetadata is a single outcomeMeta snapshot.
type OutcomeMetadata struct {
	Outcomes  []Outcome            `json:"outcomes"`
	Questions Optional[[]Question] `json:"questions,omitzero"`
	Deployers Optional[[]Deployer] `json:"deployers,omitzero"`
	FeeScale  Optional[Decimal]    `json:"feeScale,omitzero"`
}

func (m *OutcomeMetadata) UnmarshalJSON(data []byte) error {
	var next OutcomeMetadata
	if err := decodeDomainObject(data,
		requiredField("outcomes", &next.Outcomes),
		optionalField("questions", &next.Questions),
		optionalField("deployers", &next.Deployers),
		optionalField("feeScale", &next.FeeScale),
	); err != nil {
		return err
	}

	seenOutcomes := make(map[OutcomeID]struct{}, len(next.Outcomes))
	for _, outcome := range next.Outcomes {
		if _, exists := seenOutcomes[outcome.ID]; exists {
			return modelError("outcomes", "duplicate outcome identifier")
		}
		seenOutcomes[outcome.ID] = struct{}{}
	}
	if questions, ok := next.Questions.Get(); ok {
		seenQuestions := make(map[QuestionID]struct{}, len(questions))
		for _, question := range questions {
			if _, exists := seenQuestions[question.ID]; exists {
				return modelError("questions", "duplicate question identifier")
			}
			seenQuestions[question.ID] = struct{}{}
		}
	}
	if deployers, ok := next.Deployers.Get(); ok {
		seenVenues := make(map[Venue]struct{}, len(deployers))
		for _, deployer := range deployers {
			if _, exists := seenVenues[deployer.Venue]; exists {
				return modelError("deployers", "duplicate deployer venue")
			}
			seenVenues[deployer.Venue] = struct{}{}
		}
	}
	*m = next
	return nil
}

func hasDuplicate[T comparable](items []T) bool {
	seen := make(map[T]struct{}, len(items))
	for _, item := range items {
		if _, exists := seen[item]; exists {
			return true
		}
		seen[item] = struct{}{}
	}
	return false
}
