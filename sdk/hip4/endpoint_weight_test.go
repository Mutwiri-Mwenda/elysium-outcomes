package hip4

import (
	"errors"
	"sync"
	"testing"
)

func TestLookupEndpointWeight(t *testing.T) {
	tests := []struct {
		operation string
		weight    int
		dynamic   bool
		source    EndpointWeightSource
	}{
		{
			OperationL2Book,
			2,
			false,
			WeightSourceDocumented,
		},
		{
			OperationSpotClearinghouseState,
			2,
			false,
			WeightSourceDocumented,
		},
		{
			OperationOutcomeMeta,
			20,
			false,
			WeightSourceGeneralRule,
		},
		{
			OperationSettledOutcome,
			20,
			false,
			WeightSourceGeneralRule,
		},
		{
			OperationSpotMetaAndAssetCtxs,
			20,
			false,
			WeightSourceGeneralRule,
		},
		{
			OperationOutcomeTemplates,
			20,
			false,
			WeightSourceGeneralRule,
		},
		{
			OperationOutcomeDeployerLimits,
			20,
			false,
			WeightSourceGeneralRule,
		},
		{
			OperationRecentTrades,
			20,
			true,
			WeightSourceGeneralRule,
		},
	}

	for _, tt := range tests {
		t.Run(tt.operation, func(t *testing.T) {
			spec, err := LookupEndpointWeight(tt.operation)

			if err != nil {
				t.Fatal(err)
			}

			if spec.BaseWeight != tt.weight {
				t.Fatalf(
					"weight=%d, want %d",
					spec.BaseWeight,
					tt.weight,
				)
			}

			if spec.ResponseDependent != tt.dynamic {
				t.Fatal("incorrect dynamic weight classification")
			}

			if spec.Source != tt.source {
				t.Fatal("incorrect weight evidence classification")
			}
		})
	}
}

func TestLookupUnknownEndpointWeight(t *testing.T) {
	operations := []string{
		"",
		"unknown",
		"OutcomeMeta",
		"outcomeMeta ",
		" outcomeMeta",
		"exchange",
	}

	for _, operation := range operations {
		t.Run(operation, func(t *testing.T) {
			spec, err := LookupEndpointWeight(operation)

			if !errors.Is(err, ErrUnknownEndpointWeight) {
				t.Fatalf(
					"expected unknown endpoint error, got %v",
					err,
				)
			}

			if spec != (EndpointWeight{}) {
				t.Fatal("unknown endpoint returned weight data")
			}

			var typed *EndpointWeightError

			if !errors.As(err, &typed) {
				t.Fatal("expected typed endpoint error")
			}

			if typed.Operation != operation {
				t.Fatal("incorrect operation in error")
			}
		})
	}
}

func TestFixedEndpointWeight(t *testing.T) {
	operations := []string{
		OperationL2Book,
		OperationSpotClearinghouseState,
		OperationOutcomeMeta,
		OperationSettledOutcome,
		OperationSpotMetaAndAssetCtxs,
		OperationOutcomeTemplates,
		OperationOutcomeDeployerLimits,
	}

	cfg := DefaultRateLimitConfig()

	for _, operation := range operations {
		t.Run(operation, func(t *testing.T) {
			weight, err := FixedEndpointWeight(operation)

			if err != nil {
				t.Fatal(err)
			}

			if weight <= 0 {
				t.Fatal("non-positive endpoint weight")
			}

			if err := cfg.ValidateWeight(weight); err != nil {
				t.Fatal(err)
			}

			spec, err := LookupEndpointWeight(operation)

			if err != nil {
				t.Fatal(err)
			}

			if weight != spec.BaseWeight {
				t.Fatal("inconsistent endpoint weight")
			}
		})
	}
}

func TestFixedEndpointWeightRejectsDynamic(t *testing.T) {
	weight, err := FixedEndpointWeight(
		OperationRecentTrades,
	)

	if !errors.Is(err, ErrDynamicEndpointWeight) {
		t.Fatalf(
			"expected dynamic weight error, got %v",
			err,
		)
	}

	if weight != 0 {
		t.Fatal("dynamic endpoint returned a fixed weight")
	}
}

func TestFixedEndpointWeightRejectsUnknown(t *testing.T) {
	weight, err := FixedEndpointWeight("unknown")

	if !errors.Is(err, ErrUnknownEndpointWeight) {
		t.Fatal("unknown endpoint was not rejected")
	}

	if weight != 0 {
		t.Fatal("unknown endpoint returned a fixed weight")
	}
}

func TestEndpointWeightValueIsolation(t *testing.T) {
	first, err := LookupEndpointWeight(
		OperationOutcomeMeta,
	)
	if err != nil {
		t.Fatal(err)
	}

	first.BaseWeight = 0
	first.ResponseDependent = true
	first.Source = "modified"

	second, err := LookupEndpointWeight(
		OperationOutcomeMeta,
	)
	if err != nil {
		t.Fatal(err)
	}

	if second.BaseWeight != 20 {
		t.Fatal("registry weight was mutated")
	}

	if second.ResponseDependent {
		t.Fatal("registry cost model was mutated")
	}

	if second.Source != WeightSourceGeneralRule {
		t.Fatal("registry evidence was mutated")
	}
}

func TestEndpointWeightConcurrentLookup(t *testing.T) {
	const workers = 100
	const iterations = 100

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				spec, err := LookupEndpointWeight(
					OperationOutcomeMeta,
				)

				if err != nil {
					t.Error(err)
					return
				}

				if spec.BaseWeight != 20 {
					t.Error("incorrect concurrent weight")
					return
				}

				spec.BaseWeight = j
			}
		}()
	}

	wg.Wait()
}

func FuzzEndpointWeight(f *testing.F) {
	f.Add(OperationOutcomeMeta)
	f.Add(OperationL2Book)
	f.Add(OperationRecentTrades)
	f.Add("")
	f.Add("unknown")

	f.Fuzz(func(t *testing.T, operation string) {
		spec, err := LookupEndpointWeight(operation)

		if err != nil {
			if !errors.Is(err, ErrUnknownEndpointWeight) {
				t.Fatal("unexpected lookup error")
			}

			if spec != (EndpointWeight{}) {
				t.Fatal("unknown endpoint returned weight data")
			}

			return
		}

		if spec.BaseWeight <= 0 {
			t.Fatal("known endpoint has non-positive weight")
		}

		weight, fixedErr := FixedEndpointWeight(operation)

		if spec.ResponseDependent {
			if !errors.Is(
				fixedErr,
				ErrDynamicEndpointWeight,
			) {
				t.Fatal("dynamic endpoint was not rejected")
			}

			if weight != 0 {
				t.Fatal("dynamic endpoint returned fixed weight")
			}

			return
		}

		if fixedErr != nil {
			t.Fatal(fixedErr)
		}

		if weight != spec.BaseWeight {
			t.Fatal("inconsistent fixed weight")
		}
	})
}
