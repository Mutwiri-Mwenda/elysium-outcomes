package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestSpotBalances(t *testing.T) {
	address := Address("0x0334d8effe13d4a3e3b2e0b15b0c458fa69e428a")
	client := marketReadClient(t, Mainnet, OperationSpotClearinghouseState, "user", address, marketFixture(t, "balances/"+string(address)+".json"))
	state, err := client.SpotBalances(context.Background(), address)
	if err != nil || state.Network != Mainnet || state.Address != address || len(state.Balances) != 7 {
		t.Fatalf("state = %+v, err = %v", state, err)
	}
	spot := state.Balances[0]
	token, present := spot.Token.Get()
	if _, _, outcome := spot.OutcomeSide(); outcome || !present || token != 0 || spot.Total != "186.03342066" || spot.Hold != "120.90624" {
		t.Fatalf("spot = %+v", spot)
	}
	for side, entry := range state.Balances[1:3] {
		id, index, ok := entry.OutcomeSide()
		if !ok || id != 1475 || index != SideIndex(side) || !entry.Token.IsZero() || entry.Hold != "0.0" {
			t.Fatalf("outcome balance = %+v", entry)
		}
	}
	if _, err := client.SpotBalances(context.Background(), "0x123"); !errors.Is(err, ErrInvalidDomainModel) {
		t.Fatalf("invalid address error = %v", err)
	}
}

func TestAccountBalancesPresence(t *testing.T) {
	var state AccountBalances
	if err := json.Unmarshal([]byte(`{"balances":[]}`), &state); err != nil || state.Balances == nil {
		t.Fatalf("empty balances = %+v, err = %v", state, err)
	}
	for _, body := range []string{`{}`, `{"balances":null}`, `{"balances":[null]}`, `{"balances":[{"coin":"USDC","total":null,"hold":"0","entryNtl":"0"}]}`} {
		if err := json.Unmarshal([]byte(body), &state); !errors.Is(err, ErrInvalidDomainModel) {
			t.Errorf("%s: %v", body, err)
		}
	}
	if err := json.Unmarshal([]byte(`{"balances":[{"coin":"USDC","token":null,"total":"0.00","hold":"0","entryNtl":"0"}]}`), &state); err != nil ||
		!state.Balances[0].Token.IsNull() || state.Balances[0].Total != "0.00" {
		t.Fatalf("nullable token = %+v, err = %v", state, err)
	}
}
