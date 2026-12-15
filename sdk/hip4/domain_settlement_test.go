package hip4

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
)

func TestDomainSettlementFixtures(t *testing.T) {
	for _, tt := range []struct {
		file     string
		outcome  OutcomeID
		fraction SettlementFraction
		active   bool
	}{
		{"mainnet-29900.json", 29900, "1.0", false},
		{"testnet-17208.json", 17208, "0.0", true},
		{"testnet-17210.json", 17210, "0.0", true},
		{"testnet-17209.json", 0, "", false},
	} {
		t.Run(tt.file, func(t *testing.T) {
			var settlement *SettledOutcome
			if err := json.Unmarshal(readDomainFixture(t, filepath.Join("settlements", tt.file)), &settlement); err != nil {
				t.Fatal(err)
			}
			if tt.outcome == 0 {
				if settlement != nil {
					t.Fatal("null response produced a settlement report")
				}
				return
			}
			if settlement == nil || settlement.Spec.ID != tt.outcome ||
				settlement.SettleFraction != tt.fraction || settlement.Details != "template" {
				t.Fatalf("incorrect reported settlement: %+v", settlement)
			}
			question, ok := settlement.Question.Get()
			active, activeOK := question.Reference.Active()
			if ok != tt.active || activeOK != tt.active || (activeOK && active != 1283) {
				t.Fatalf("incorrect question reference: id=%v active=%v question=%v", active, activeOK, ok)
			}
		})
	}
}

func TestDomainSettlementFractions(t *testing.T) {
	for _, tt := range []struct {
		text  string
		valid bool
	}{
		{"0", true}, {"-0.000", true}, {"0001.000", true}, {"0.9999999999999999999999999999", true},
		{"1.0000000000000000000000000001", false}, {"-0.0000000000000000000000000001", false},
		{"10000000000000000000000000000", false}, {"", false}, {"1e-1", false}, {" 0.1", false},
	} {
		t.Run(tt.text, func(t *testing.T) {
			value := SettlementFraction("0.5")
			err := json.Unmarshal([]byte(`"`+tt.text+`"`), &value)
			if !tt.valid {
				if !errors.Is(err, ErrInvalidDomainModel) || value != "0.5" {
					t.Fatalf("invalid fraction changed the receiver: value=%q err=%v", value, err)
				}
				return
			}
			if err != nil || string(value) != tt.text {
				t.Fatalf("valid fraction lost precision: value=%q err=%v", value, err)
			}
		})
	}
}

func TestDomainSpotBalanceOptionalToken(t *testing.T) {
	names, err := filepath.Glob("../../experiments/hip4/balances/*.json")
	if err != nil || len(names) == 0 {
		t.Fatalf("balance fixtures: %v, %v", names, err)
	}
	var sawSpot, sawOutcome bool
	for _, name := range names {
		var result struct{ Balances []SpotBalance }
		if err := json.Unmarshal(readDomainFixture(t, filepath.Join("balances", filepath.Base(name))), &result); err != nil {
			t.Fatal(err)
		}
		for _, entry := range result.Balances {
			if token, ok := entry.Token.Get(); entry.Coin == "USDC" && ok && token == 0 {
				sawSpot = true
			}
			if len(entry.Coin) > 0 && entry.Coin[0] == '+' && entry.Token.IsZero() {
				sawOutcome = true
			}
		}
	}
	if !sawSpot || !sawOutcome {
		t.Fatal("fixtures did not retain separate zero and missing indices")
	}
	var balance SpotBalance
	if err := json.Unmarshal([]byte(`{"coin":"USDC","token":null,"total":"0.000","hold":"0","entryNtl":"0"}`), &balance); err != nil ||
		!balance.Token.IsNull() || balance.Total != "0.000" {
		t.Fatalf("null index or exact zero was lost: %+v, %v", balance, err)
	}
}
