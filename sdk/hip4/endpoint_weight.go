package hip4

// EndpointWeightSource describes the evidence
// supporting an endpoint's base request weight.
type EndpointWeightSource string

const (
	// WeightSourceDocumented indicates an explicitly documented fixed or base weight.
	WeightSourceDocumented EndpointWeightSource = "documented"

	// WeightSourceGeneralRule indicates the general documented Info endpoint weighting rule.
	WeightSourceGeneralRule EndpointWeightSource = "general_rule"
)

const (
	// OperationOutcomeMeta names the outcomeMeta metadata read.
	OperationOutcomeMeta = "outcomeMeta"

	// OperationSettledOutcome names the settledOutcome historical settlement read.
	OperationSettledOutcome = "settledOutcome"

	// OperationL2Book names the l2Book snapshot read.
	OperationL2Book = "l2Book"

	// OperationRecentTrades names the response-dependent endpoint; its live use is intentionally rejected by fixed-weight admission.
	OperationRecentTrades = "recentTrades"

	// OperationSpotClearinghouseState names the native public-account spot balance read.
	OperationSpotClearinghouseState = "spotClearinghouseState"

	// OperationSpotMetaAndAssetCtxs names the combined spot metadata/context read.
	OperationSpotMetaAndAssetCtxs = "spotMetaAndAssetCtxs"

	// OperationOutcomeTemplates names the deployment-template metadata read.
	OperationOutcomeTemplates = "outcomeTemplates"

	// OperationOutcomeDeployerLimits names the deployer-limit metadata read.
	OperationOutcomeDeployerLimits = "outcomeDeployerLimits"

	// OperationOrderStatus names the owner-scoped native order status read.
	OperationOrderStatus = "orderStatus"
	// OperationUserRole names the native public-account role read.
	OperationUserRole = "userRole"
	// OperationUserAbstraction names the native public-account balance-mode read.
	OperationUserAbstraction = "userAbstraction"
	// OperationOpenOrders names the owner-scoped open orders read.
	OperationOpenOrders = "openOrders"
	// OperationUserFills names the bounded recent fills read with response-dependent admission.
	OperationUserFills = "userFills"
	// OperationUserFillsByTime reads a bounded historical fill page.
	OperationUserFillsByTime = "userFillsByTime"
	// OperationUserFees reads owner-specific fee rates.
	OperationUserFees = "userFees"
	// OperationReferral reads reported referral attribution.
	OperationReferral = "referral"
)

// EndpointWeight describes the known cost model
// for a supported information endpoint.
type EndpointWeight struct {
	// BaseWeight is the base admission cost in weight units.
	BaseWeight int
	// ResponseDependent indicates that a fixed debit cannot safely cover the endpoint.
	ResponseDependent bool
	// Source identifies the evidence category for this weight.
	Source EndpointWeightSource
}

// LookupEndpointWeight returns the currently known
// request weight model.
//
// A switch is used instead of a mutable package-level
// map to prevent accidental registry modification.
func LookupEndpointWeight(
	operation string,
) (EndpointWeight, error) {
	switch operation {
	case OperationOrderStatus, OperationL2Book,
		OperationSpotClearinghouseState:

		return EndpointWeight{
			BaseWeight: 2,
			Source:     WeightSourceDocumented,
		}, nil

	case OperationUserRole:
		return EndpointWeight{BaseWeight: 60, Source: WeightSourceDocumented}, nil
	case OperationUserFees, OperationReferral, OperationUserAbstraction, OperationOpenOrders, OperationOutcomeMeta,
		OperationSettledOutcome,
		OperationSpotMetaAndAssetCtxs,
		OperationOutcomeTemplates,
		OperationOutcomeDeployerLimits:

		return EndpointWeight{
			BaseWeight: 20,
			Source:     WeightSourceGeneralRule,
		}, nil

	case OperationCandleSnapshot, OperationUserFills, OperationUserFillsByTime, OperationRecentTrades:

		return EndpointWeight{
			BaseWeight:        20,
			ResponseDependent: true,
			Source:            WeightSourceGeneralRule,
		}, nil

	default:
		return EndpointWeight{}, &EndpointWeightError{
			Operation: operation,
			Reason:    ErrUnknownEndpointWeight,
		}
	}
}

// FixedEndpointWeight returns a weight only when
// the endpoint has a fixed cost under the current
// documented or inferred weight model.
//
// Response-dependent endpoints require a separate
// conservative accounting strategy.
func FixedEndpointWeight(operation string) (int, error) {
	spec, err := LookupEndpointWeight(operation)
	if err != nil {
		return 0, err
	}

	if spec.ResponseDependent {
		return 0, &EndpointWeightError{
			Operation: operation,
			Reason:    ErrDynamicEndpointWeight,
		}
	}

	return spec.BaseWeight, nil
}
