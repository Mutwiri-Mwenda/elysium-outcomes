package hip4

// EndpointWeightSource describes the evidence
// supporting an endpoint's base request weight.
type EndpointWeightSource string

const (
	WeightSourceDocumented EndpointWeightSource = "documented"

	WeightSourceGeneralRule EndpointWeightSource = "general_rule"
)

const (
	OperationOutcomeMeta = "outcomeMeta"

	OperationSettledOutcome = "settledOutcome"

	OperationL2Book = "l2Book"

	OperationRecentTrades = "recentTrades"

	OperationSpotClearinghouseState = "spotClearinghouseState"

	OperationSpotMetaAndAssetCtxs = "spotMetaAndAssetCtxs"

	OperationOutcomeTemplates = "outcomeTemplates"

	OperationOutcomeDeployerLimits = "outcomeDeployerLimits"

	OperationOrderStatus = "orderStatus"
	OperationOpenOrders  = "openOrders"
	OperationUserFills   = "userFills"
)

// EndpointWeight describes the known cost model
// for a supported information endpoint.
type EndpointWeight struct {
	BaseWeight        int
	ResponseDependent bool
	Source            EndpointWeightSource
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

	case OperationOpenOrders, OperationOutcomeMeta,
		OperationSettledOutcome,
		OperationSpotMetaAndAssetCtxs,
		OperationOutcomeTemplates,
		OperationOutcomeDeployerLimits:

		return EndpointWeight{
			BaseWeight: 20,
			Source:     WeightSourceGeneralRule,
		}, nil

	case OperationUserFills, OperationRecentTrades:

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
