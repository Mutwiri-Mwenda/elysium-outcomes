package hip4

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const testOutcomeDefinition = `{"outcome":9007199254740993,"name":"template:scalarPrice","description":"raw:内容","sideSpecs":[{"name":"template:Long"},{"name":"template:Short"}]}`
const testQuestionDefinition = `{"question":0,"name":"Group","description":"","namedOutcomes":[0,9007199254740993],"settledNamedOutcomes":[18446744073709551615],"fallbackOutcome":0}`

func TestDomainExactIdentifiersAndDecimals(t *testing.T) {
	var id OutcomeID
	for _, number := range []uint64{0, 1, 9007199254740993, ^uint64(0)} {
		wire := strconv.FormatUint(number, 10)
		if err := json.Unmarshal([]byte(wire), &id); err != nil || id != OutcomeID(number) {
			t.Fatalf("integer %s changed: %d, %v", wire, id, err)
		}
		data, err := json.Marshal(id)
		if err != nil || string(data) != wire {
			t.Fatalf("encoded ID = %s, %v", data, err)
		}
	}
	for _, raw := range []string{`18446744073709551616`, `-1`, `1.0`, `1e2`, `"1"`, `null`} {
		if err := json.Unmarshal([]byte(raw), &id); !errors.Is(err, ErrInvalidDomainModel) || id != OutcomeID(^uint64(0)) {
			t.Fatalf("invalid ID was accepted or changed receiver: %s => %d, %v", raw, id, err)
		}
	}
	for _, side := range []string{"2", "-1", "256", "null", `"1"`} {
		var index SideIndex
		if err := json.Unmarshal([]byte(side), &index); !errors.Is(err, ErrInvalidDomainModel) {
			t.Fatalf("unsupported side %s: %v", side, err)
		}
	}

	for _, value := range []string{"000000.00100", "-0.00", strings.Repeat("9", 4096) + ".123400"} {
		var decimal Decimal
		data, _ := json.Marshal(value)
		if err := json.Unmarshal(data, &decimal); err != nil || decimal.String() != value {
			t.Fatalf("exact decimal lost: length %d, error %v", len(value), err)
		}
		encoded, err := json.Marshal(decimal)
		if err != nil || !bytes.Equal(encoded, data) {
			t.Fatalf("decimal output changed: %v", err)
		}
	}
	for _, raw := range []string{`""`, `".1"`, `"1."`, `"１"`, `"1e-6"`, `"NaN"`, `" 1"`, `"+1"`, `null`, `1.2`} {
		var decimal Decimal
		if err := json.Unmarshal([]byte(raw), &decimal); !errors.Is(err, ErrInvalidDomainModel) {
			t.Fatalf("invalid decimal accepted: %s, %v", raw, err)
		}
	}
}

func TestDomainReuseAndUnknownFields(t *testing.T) {
	var outcome Outcome
	extended := testOutcomeDefinition[:len(testOutcomeDefinition)-1] + `,"venue":"x","quoteToken":null,"deployerFeeScale":"0.000","Outcome":17,"future":{"extra":[]}}`
	if err := json.Unmarshal([]byte(extended), &outcome); err != nil {
		t.Fatal(err)
	}
	scale, ok := outcome.DeployerFeeScale.Get()
	if !ok || scale != "0.000" || !outcome.QuoteToken.IsNull() || outcome.ID != 9007199254740993 {
		t.Fatalf("unexpected optional or identifier state: %+v", outcome)
	}
	encoded, err := json.Marshal(outcome)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(encoded, []byte(`"quoteToken":null`)) || bytes.Contains(encoded, []byte(`"future"`)) {
		t.Fatalf("unexpected encoding: %s", encoded)
	}
	if err := json.Unmarshal([]byte(testOutcomeDefinition), &outcome); err != nil {
		t.Fatal(err)
	}
	if !outcome.Venue.IsZero() || !outcome.QuoteToken.IsZero() || !outcome.DeployerFeeScale.IsZero() {
		t.Fatal("reused outcome retained optional state")
	}
	before := outcome
	if err := json.Unmarshal([]byte(`{"outcome":42,"name":"changed","description":"","sideSpecs":null}`), &outcome); err == nil ||
		!reflect.DeepEqual(before, outcome) {
		t.Fatalf("failed decode did not preserve prior outcome: %v", err)
	}

	for _, fixture := range []string{
		`{"outcomes":[` + testOutcomeDefinition + "," + testOutcomeDefinition + `]}`,
		`{"outcomes":[],"questions":[` + testQuestionDefinition + "," + testQuestionDefinition + `]}`,
		`{"outcomes":[],"deployers":[{"deployer":"0x0000000000000000000000000000000000000001","venue":"ab"},{"deployer":"0x0000000000000000000000000000000000000002","venue":"ab"}]}`,
		`{"outcomes":null}`,
		`{"outcomes":{}}`,
	} {
		var metadata OutcomeMetadata
		if err := json.Unmarshal([]byte(fixture), &metadata); !errors.Is(err, ErrInvalidDomainModel) {
			t.Fatalf("invalid metadata accepted: %v", err)
		}
	}
	var metadata OutcomeMetadata
	if err := json.Unmarshal([]byte(`{"outcomes":[],"questions":[],"deployers":null}`), &metadata); err != nil {
		t.Fatal(err)
	}
	questions, present := metadata.Questions.Get()
	if !present || questions == nil || len(questions) != 0 || !metadata.Deployers.IsNull() || !metadata.FeeScale.IsZero() {
		t.Fatal("empty, null and absent collections were conflated")
	}
	if _, err := json.Marshal(Some([]Question(nil))); !errors.Is(err, ErrInvalidDomainModel) {
		t.Fatalf("present value encoded into ambiguous null: %v", err)
	}
}

func TestDomainOpaqueVariants(t *testing.T) {
	for _, role := range []string{
		`"question"`,
		`{"standaloneOutcome":{"sideNames":["Beyond","Within"]}}`,
		`{"questionOutcome":{"parent":"a"}}`,
		`{"futureRole":{"flag":true}}`,
	} {
		var template OutcomeTemplate
		input := `{"id":"a","role":` + role + `,"name":"{name}","description":"","keywords":[["name","futureHint"]]}`
		if err := json.Unmarshal([]byte(input), &template); err != nil || string(template.Role) != role ||
			len(template.Keywords) != 1 || template.Keywords[0].Hint != "futureHint" {
			t.Fatalf("documented or future template role lost: %v", err)
		}
		encoded, err := json.Marshal(template)
		if err != nil || !bytes.Contains(encoded, []byte(`["name","futureHint"]`)) {
			t.Fatalf("template keyword tuple was lost: %v", err)
		}
	}
	var template OutcomeTemplate
	if err := json.Unmarshal([]byte(`{"id":"a","role":"question","name":"x","description":"","keywords":[["a"]]}`), &template); !errors.Is(err, ErrInvalidDomainModel) {
		t.Fatalf("malformed keyword tuple accepted: %v", err)
	}

	var ref SettlementQuestionRef
	data := []byte(`{"future":{"id":9007199254740993}}`)
	if err := json.Unmarshal(data, &ref); err != nil {
		t.Fatal(err)
	}
	data[2] = 'x'
	if _, ok := ref.Active(); ok {
		t.Fatal("an unknown reference was interpreted as active")
	}
	got, err := ref.MarshalJSON()
	if err != nil || string(got) != `{"future":{"id":9007199254740993}}` {
		t.Fatalf("opaque reference did not own its input: %s, %v", got, err)
	}
	got[2] = 'x'
	got, _ = ref.MarshalJSON()
	if string(got) != `{"future":{"id":9007199254740993}}` {
		t.Fatal("marshal output aliases reference storage")
	}
}

func TestDomainObservedFinancialValues(t *testing.T) {
	var orderBook struct {
		Levels [][]struct{ Px, Sz Decimal }
	}
	if err := json.Unmarshal(readDomainFixture(t, "orderbook-629580.json"), &orderBook); err != nil ||
		len(orderBook.Levels) != 2 || len(orderBook.Levels[0]) == 0 ||
		orderBook.Levels[0][0].Px != "0.50545" || orderBook.Levels[0][0].Sz != "99.0" {
		t.Fatalf("book decimals not preserved: %v", err)
	}
	var trades []struct{ Px, Sz Decimal }
	if err := json.Unmarshal(readDomainFixture(t, "trades-14911.json"), &trades); err != nil ||
		len(trades) == 0 || trades[0].Px != "0.89426" || trades[0].Sz != "142.0" {
		t.Fatalf("trade decimals not preserved: %v", err)
	}
	var contexts []json.RawMessage
	if err := json.Unmarshal(readDomainFixture(t, "spot-asset-contexts.json"), &contexts); err != nil || len(contexts) != 2 {
		t.Fatalf("invalid spot contexts fixture: %v", err)
	}
	var meta struct {
		Tokens []struct {
			Index   TokenIndex
			TokenID TokenID
		}
	}
	if err := json.Unmarshal(contexts[0], &meta); err != nil || len(meta.Tokens) == 0 ||
		meta.Tokens[0].Index != 0 || meta.Tokens[0].TokenID != "0x6d1e7cde53ba9467b783cb7c530ce054" {
		t.Fatalf("spot index and token ID conflated: %v", err)
	}
	var values []struct{ DayNtlVlm Decimal }
	if err := json.Unmarshal(contexts[1], &values); err != nil || len(values) == 0 ||
		values[0].DayNtlVlm != "995368.7237729995" {
		t.Fatalf("spot context decimals not preserved: %v", err)
	}
}

func fuzzDomainRoundTrip[T any](t *testing.T, input []byte, equal func(T, T) bool) {
	t.Helper()
	var first, second T
	if err := json.Unmarshal(input, &first); err != nil {
		return
	}
	wire, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("decoded value cannot be encoded: %v", err)
	}
	if err := json.Unmarshal(wire, &second); err != nil {
		t.Fatalf("encoded value cannot be decoded: %v", err)
	}
	if !equal(first, second) {
		t.Fatal("recognized values changed on round trip")
	}
}

func FuzzDomainOutcome(f *testing.F) {
	f.Add([]byte(testOutcomeDefinition))
	f.Add([]byte(`{"outcome":1,"outcome":2}`))
	f.Fuzz(func(t *testing.T, input []byte) {
		fuzzDomainRoundTrip(t, input, func(a, b Outcome) bool { return reflect.DeepEqual(a, b) })
	})
}

func FuzzDomainQuestion(f *testing.F) {
	f.Add([]byte(testQuestionDefinition))
	f.Add([]byte(`{"question":1,"name":"x","description":"","namedOutcomes":[null]}`))
	f.Fuzz(func(t *testing.T, input []byte) {
		fuzzDomainRoundTrip(t, input, func(a, b Question) bool { return reflect.DeepEqual(a, b) })
	})
}

func FuzzDomainSubDeployer(f *testing.F) {
	f.Add([]byte(`["futureAction",["0x1c867861e0cffb0eba07d9d94f716189c130dac6"]]`))
	f.Add([]byte(`["settleOutcome",[]]`))
	f.Add([]byte(`["settleOutcome",null]`))
	f.Fuzz(func(t *testing.T, input []byte) {
		fuzzDomainRoundTrip(t, input, func(a, b SubDeployerEntry) bool { return reflect.DeepEqual(a, b) })
	})
}

func FuzzDomainDecimal(f *testing.F) {
	f.Add([]byte(`"-000.0000"`))
	f.Add([]byte(`"1e-9"`))
	f.Add([]byte(`"9999999999999999999999999999.0000100"`))
	f.Fuzz(func(t *testing.T, input []byte) {
		fuzzDomainRoundTrip(t, input, func(a, b Decimal) bool { return a == b })
	})
}

func FuzzDomainSettlement(f *testing.F) {
	f.Add([]byte(`{"spec":{"outcome":1,"name":"","description":"","sideSpecs":[{"name":"Long"},{"name":"Short"}]},"settleFraction":"0.5","details":""}`))
	f.Add([]byte(`{"spec":null,"settleFraction":"1.1","details":""}`))
	f.Add([]byte("null"))
	f.Fuzz(func(t *testing.T, input []byte) {
		fuzzDomainRoundTrip(t, input, func(a, b *SettledOutcome) bool {
			if a == nil || b == nil {
				return a == b
			}
			if !reflect.DeepEqual(a.Spec, b.Spec) || a.SettleFraction != b.SettleFraction || a.Details != b.Details ||
				a.Question.IsZero() != b.Question.IsZero() || a.Question.IsNull() != b.Question.IsNull() {
				return false
			}
			qa, oka := a.Question.Get()
			qb, okb := b.Question.Get()
			if oka != okb || qa.Name != qb.Name || qa.Description != qb.Description {
				return false
			}
			if !oka {
				return true
			}
			ida, activeA := qa.Reference.Active()
			idb, activeB := qb.Reference.Active()
			return ida == idb && activeA == activeB
		})
	})
}

func BenchmarkDomainOutcomeMetadata(b *testing.B) {
	for _, network := range []string{"mainnet", "testnet"} {
		data := readDomainFixture(b, network+"-outcome-meta.json")
		b.Run(network+"/decode-and-validate", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				var metadata OutcomeMetadata
				if err := json.Unmarshal(data, &metadata); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(network+"/validate-outcomes", func(b *testing.B) {
			var metadata OutcomeMetadata
			if err := json.Unmarshal(data, &metadata); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				for _, outcome := range metadata.Outcomes {
					if err := outcome.Validate(); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
