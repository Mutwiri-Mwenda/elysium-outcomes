package hip4

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func readDomainFixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "experiments", "hip4", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDomainOutcomeMetadataFixtures(t *testing.T) {
	for _, tt := range []struct {
		network      string
		outcome      OutcomeID
		omittedVenue OutcomeID
		side0, side1 string
	}{
		{"mainnet", 58209, 66019, "template:Long", "template:Short"},
		{"testnet", 15383, 10217, "template:Over", "template:Under"},
	} {
		t.Run(tt.network, func(t *testing.T) {
			var metadata OutcomeMetadata
			if err := json.Unmarshal(readDomainFixture(t, tt.network+"-outcome-meta.json"), &metadata); err != nil {
				t.Fatal(err)
			}
			byID := make(map[OutcomeID]Outcome, len(metadata.Outcomes))
			for _, outcome := range metadata.Outcomes {
				byID[outcome.ID] = outcome
			}
			example := byID[tt.outcome]
			zero, zeroOK := example.Side(Side0)
			one, oneOK := example.Side(Side1)
			if !zeroOK || !oneOK || zero.Name != tt.side0 || one.Name != tt.side1 {
				t.Fatalf("fixture side labels changed: %+v", example.SideSpecs)
			}
			if _, ok := example.Side(2); ok {
				t.Fatal("unsupported side index resolved")
			}
			omitted, ok := byID[tt.omittedVenue]
			if !ok || !omitted.Venue.IsZero() {
				t.Fatal("omitted venue was synthesized")
			}
			deployers, ok := metadata.Deployers.Get()
			if !ok || len(deployers) == 0 {
				t.Fatal("missing reported deployers")
			}
			if tt.network == "mainnet" {
				entries, ok := deployers[0].SubDeployers.Get()
				if !ok || len(entries) == 0 || entries[0].Action != "registerAndAssociateNamedOutcomeFromTemplate" ||
					!slices.Equal(entries[0].Addresses, []Address{"0x1c867861e0cffb0eba07d9d94f716189c130dac6"}) {
					t.Fatal("deployer tuple did not retain its action and addresses")
				}
			} else {
				questions, _ := metadata.Questions.Get()
				found := false
				for _, question := range questions {
					if question.ID != 1283 {
						continue
					}
					found = true
					settled, _ := question.SettledNamedOutcomes.Get()
					if !slices.Equal(settled, []OutcomeID{17208, 17210}) {
						t.Fatalf("settled references changed: %v", settled)
					}
					for _, id := range settled {
						if _, present := byID[id]; present {
							t.Fatalf("fixture unexpectedly contains historical outcome %d", id)
						}
					}
				}
				if !found {
					t.Fatal("grouped question missing")
				}
			}
		})
	}
}

func TestDomainCoreInvalidStructures(t *testing.T) {
	for _, tt := range []struct {
		name, input, path string
		target            func() any
	}{
		{"missing outcome ID", `{"name":"x","description":"","sideSpecs":[{"name":"Up"},{"name":"Down"}]}`, "outcome", func() any { return new(Outcome) }},
		{"duplicate ID field", `{"outcome":1,"outcome":2}`, "outcome", func() any { return new(Outcome) }},
		{"wrong side count", `{"outcome":1,"name":"x","description":"","sideSpecs":[{"name":"Up"}]}`, "sideSpecs", func() any { return new(Outcome) }},
		{"null side", `{"outcome":1,"name":"x","description":"","sideSpecs":[{"name":"Up"},null]}`, "sideSpecs", func() any { return new(Outcome) }},
		{"null reference", `{"question":0,"name":"x","description":"","namedOutcomes":[null]}`, "namedOutcomes", func() any { return new(Question) }},
		{"duplicate named reference", `{"question":1,"name":"x","description":"","namedOutcomes":[1,1]}`, "namedOutcomes", func() any { return new(Question) }},
		{"tuple length", `["action"]`, "", func() any { return new(SubDeployerEntry) }},
		{"tuple null list", `["action",null]`, "[1]", func() any { return new(SubDeployerEntry) }},
		{"malformed address", `["action",["private fixture value"]]`, "[1]", func() any { return new(SubDeployerEntry) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := json.Unmarshal([]byte(tt.input), tt.target())
			var modelErr *ModelError
			if !errors.Is(err, ErrInvalidDomainModel) || !errors.As(err, &modelErr) || modelErr.Path != tt.path {
				t.Fatalf("error=%v, want domain path %q", err, tt.path)
			}
		})
	}
}
