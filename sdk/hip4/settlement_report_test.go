package hip4

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestOutcomeSettlement(t *testing.T) {
	for _, tc := range []struct {
		network  Network
		id       OutcomeID
		fraction SettlementFraction
	}{
		{Mainnet, 29900, "1.0"},
		{Testnet, 17208, "0.0"},
		{Testnet, 17209, ""},
		{Testnet, 17210, "0.0"},
	} {
		name := fmt.Sprintf("settlements/%s-%d.json", tc.network, tc.id)
		t.Run(name, func(t *testing.T) {
			client := marketReadClient(t, tc.network, OperationSettledOutcome, "outcome", tc.id, marketFixture(t, name))
			result, err := client.OutcomeSettlement(context.Background(), tc.id)
			if tc.fraction == "" {
				if result != nil || err != nil {
					t.Fatalf("absent report = %+v, err = %v", result, err)
				}
				return
			}
			if err != nil || result == nil || result.Network != tc.network || result.Report.Spec.ID != tc.id ||
				result.Report.Spec.Name == "" || result.Report.SettleFraction != tc.fraction {
				t.Fatalf("report = %+v, err = %v", result, err)
			}
			if tc.network == Testnet {
				question, present := result.Report.Question.Get()
				id, active := question.Reference.Active()
				if !present || !active || id != 1283 {
					t.Fatalf("question = %+v", question)
				}
			}
		})
	}
}

func TestOutcomeSettlementValidation(t *testing.T) {
	body := marketFixture(t, "settlements/mainnet-29900.json")
	invalid := bytes.Replace(body, []byte(`"settleFraction":"1.0"`), []byte(`"settleFraction":"1.00001"`), 1)
	for _, tc := range []struct {
		id   OutcomeID
		body []byte
	}{{29901, body}, {29900, invalid}} {
		client := marketReadClient(t, Mainnet, OperationSettledOutcome, "outcome", tc.id, tc.body)
		var decode *DecodeError
		if result, err := client.OutcomeSettlement(context.Background(), tc.id); result != nil || !errors.As(err, &decode) {
			t.Fatalf("report = %+v, err = %v", result, err)
		}
	}
	body = bytes.Replace(body, []byte(`"details":"template"`), []byte(`"details":"future:opaque"`), 1)
	client := marketReadClient(t, Mainnet, OperationSettledOutcome, "outcome", 29900, body)
	report, err := client.OutcomeSettlement(context.Background(), 29900)
	if err != nil || report.Report.Details != "future:opaque" {
		t.Fatalf("report = %+v, err = %v", report, err)
	}
}
