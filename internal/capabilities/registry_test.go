package capabilities

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

func TestRuntimeCannotExceedResearchApproval(t *testing.T) {
	body, err := os.ReadFile("../../docs/research/track-c/capabilities.json")
	if err != nil {
		t.Fatal(err)
	}
	var research struct {
		Operations []struct {
			Operation        string
			Network          hip4.Network
			Enabled          bool
			SelectedProvider *string
		}
	}
	if err := json.Unmarshal(body, &research); err != nil {
		t.Fatal(err)
	}
	for _, network := range []hip4.Network{hip4.Mainnet, hip4.Testnet} {
		r := ForNetwork(network)
		if r.Execution != "disabled" || len(r.Operations) != 19 {
			t.Fatal(r)
		}
		for _, op := range r.Operations {
			found := false
			for _, prior := range research.Operations {
				if prior.Network == network && prior.Operation == op.Operation {
					found = true
					if op.Enabled && (!prior.Enabled || prior.SelectedProvider == nil || op.Provider == nil || *op.Provider != *prior.SelectedProvider) {
						t.Fatal("runtime exceeds research", op)
					}
				}
			}
			if !found || (!op.Enabled && (op.Provider != nil || op.Blocker == "")) {
				t.Fatal(op)
			}
		}
	}
	if len(ForNetwork("unknown").Operations) != 0 {
		t.Fatal("unknown network enabled")
	}
}
