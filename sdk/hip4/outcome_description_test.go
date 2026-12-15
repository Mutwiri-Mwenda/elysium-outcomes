package hip4

import (
	"encoding/json"
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const binaryFixtureDescription = "perp:xyz:XYZ100|priceDescription:the Hyperliquid xyz:XYZ100 perp trade|seconds:90|threshold:26460|time:20261214-2100"
const sportsFixtureDescription = "competition:Chinese Super Leag|contestType:match|officialSource:cfl-china.cn|participantA:Shanghai Port FC|participantB:Beijing Guoan FC|resolutionDeadline:20260912-1135|scheduledStart:20260912-1135|season:2026|sport:Soccer|stage:Regular Season"

func TestDescriptionGrammar(t *testing.T) {
	for _, tt := range []struct {
		raw   string
		kind  DescriptionKind
		codes []DescriptionIssueCode
	}{
		{"", DescriptionEmpty, nil},
		{"free text", DescriptionPlainText, nil},
		{"Match result: free text", DescriptionUnknown, []DescriptionIssueCode{DescriptionInvalidKey}},
		{":empty key", DescriptionMalformed, []DescriptionIssueCode{DescriptionInvalidKey}},
		{"x:a:b|x:|未知:✓", DescriptionStructured, []DescriptionIssueCode{DescriptionDuplicateKey}},
		{"x:y||not-a-pair|okay:yes", DescriptionPartial, []DescriptionIssueCode{DescriptionMissingSeparator, DescriptionMissingSeparator}},
		{"|", DescriptionMalformed, []DescriptionIssueCode{DescriptionMissingSeparator, DescriptionMissingSeparator}},
		{"a:b|x:\xff", DescriptionPartial, []DescriptionIssueCode{DescriptionInvalidUTF8}},
		{"x:y|", DescriptionPartial, []DescriptionIssueCode{DescriptionMissingSeparator}},
		{" key:value", DescriptionUnknown, []DescriptionIssueCode{DescriptionInvalidKey}},
	} {
		t.Run(tt.raw, func(t *testing.T) {
			result := ParseDescription("template:FutureExperiment", tt.raw)
			if result.Kind != tt.kind || result.Raw != tt.raw || result.TemplateID != "FutureExperiment" ||
				len(result.Issues) != len(tt.codes) {
				t.Fatalf("unexpected parse: %+v", result)
			}
			for i, code := range tt.codes {
				if result.Issues[i].Code != code {
					t.Fatalf("issue %d: %v, want %v", i, result.Issues[i], code)
				}
			}
			if _, err := result.BinaryPrice(); !errors.Is(err, ErrUnsupportedDescriptionTemplate) {
				t.Fatalf("unknown template interpreted: %v", err)
			}
			if tt.raw == "x:a:b|x:|未知:✓" {
				want := []DescriptionField{{0, "x", "a:b"}, {1, "x", ""}, {2, "未知", "✓"}}
				if !reflect.DeepEqual(result.Fields, want) {
					t.Fatalf("ordered occurrences changed: %v", result.Fields)
				}
			}
		})
	}
	if got := ParseDescription("template:", ""); len(got.Issues) != 1 ||
		got.Issues[0] != (DescriptionIssue{-1, DescriptionMissingTemplate}) {
		t.Fatalf("empty template ID was not reported: %+v", got)
	}
	long := strings.Repeat("x:", 100_000)
	if got := ParseDescription("template:future", "k:"+long); len(got.Fields) != 1 || got.Fields[0].Value != long {
		t.Fatal("large value lost its original content")
	}
}

func TestDescriptionBinaryPrice(t *testing.T) {
	d := ParseDescription("template:binaryPrice", binaryFixtureDescription)
	got, err := d.BinaryPrice()
	window, hasWindow := got.WindowSeconds.Get()
	price, hasPrice := got.PriceDescription.Get()
	if err != nil || got.Perp != "xyz:XYZ100" || got.Threshold != "26460" ||
		!hasWindow || window != 90 || !hasPrice || price != "the Hyperliquid xyz:XYZ100 perp trade" ||
		!got.TimeUTC.Equal(time.Date(2026, 12, 14, 21, 0, 0, 0, time.UTC)) || got.TimeUTC.Location() != time.UTC {
		t.Fatalf("incorrect interpretation: %+v, %v", got, err)
	}
	legacy, err := ParseDescription("template:binaryPrice", "perp:PURR|threshold:1.522500|time:20260731-1912").BinaryPrice()
	if err != nil || legacy.Threshold != "1.522500" || !legacy.PriceDescription.IsZero() || !legacy.WindowSeconds.IsZero() {
		t.Fatalf("legacy fields were defaulted or rounded: %+v, %v", legacy, err)
	}
	for _, tt := range []struct {
		raw  string
		path string
	}{
		{"perp:xyz:XYZ100|threshold:1", "time"},
		{"perp:|threshold:1|time:20261214-2100", "perp"},
		{binaryFixtureDescription + "|threshold:999", "threshold"},
		{binaryFixtureDescription + "|seconds:9", "seconds"},
		{"perp:o|threshold:1|time:20260230-2100", "time"},
		{"perp:o|threshold:1|time:20261214-2100Z", "time"},
		{"perp:o|threshold:-1|time:20261214-2100", "threshold"},
		{"perp:o|threshold:1e9|time:20261214-2100", "threshold"},
		{"perp:o|threshold:1|time:20261214-2100|seconds:18446744073709551616", "seconds"},
		{"perp:o|threshold:1|time:20261214-2100|seconds:-2", "seconds"},
		{binaryFixtureDescription + "|invalid", "description"},
	} {
		_, err := ParseDescription("template:binaryPrice", tt.raw).BinaryPrice()
		var modelErr *ModelError
		if !errors.As(err, &modelErr) || modelErr.Path != tt.path {
			t.Errorf("interpretation error = %v, want path %s", err, tt.path)
		}
	}
	withExtra := ParseDescription("template:binaryPrice", "perp:o|threshold:0.000|time:20261214-2100|seconds:0|future:|future:2")
	got, err = withExtra.BinaryPrice()
	if seconds, present := got.WindowSeconds.Get(); err != nil || !present || seconds != 0 ||
		got.Threshold != "0.000" || len(withExtra.Fields) != 6 || len(withExtra.Issues) != 1 {
		t.Fatalf("zero, unknown fields or duplicate diagnostics lost: %+v, %v", got, err)
	}
}

type fixtureDescription struct{ name, raw string }

func descriptionsFromSnapshot(t testing.TB, fixture string) []fixtureDescription {
	t.Helper()
	var metadata OutcomeMetadata
	if err := json.Unmarshal(readDomainFixture(t, fixture), &metadata); err != nil {
		t.Fatal(err)
	}
	questions, _ := metadata.Questions.Get()
	inputs := make([]fixtureDescription, 0, len(metadata.Outcomes)+len(questions))
	for _, outcome := range metadata.Outcomes {
		inputs = append(inputs, fixtureDescription{outcome.Name, outcome.Description})
	}
	for _, question := range questions {
		inputs = append(inputs, fixtureDescription{question.Name, question.Description})
	}
	return inputs
}

func TestDescriptionHistoricalCorpus(t *testing.T) {
	type counts struct {
		kinds                                          map[DescriptionKind]int
		recognized, unknown, untagged, success, failed int
	}
	audit := func(t *testing.T, inputs []fixtureDescription) counts {
		t.Helper()
		summary := counts{kinds: make(map[DescriptionKind]int)}
		unknownNames := make(map[string]bool)
		for _, input := range inputs {
			d := ParseDescription(input.name, input.raw)
			if d.Raw != input.raw {
				t.Fatal("original description changed")
			}
			summary.kinds[d.Kind]++
			switch d.TemplateID {
			case "binaryPrice":
				summary.recognized++
				if _, err := d.BinaryPrice(); err != nil {
					summary.failed++
					t.Errorf("historical binaryPrice failed interpretation: %v", err)
				} else {
					summary.success++
				}
			case "":
				summary.untagged++
			default:
				summary.unknown++
				unknownNames[d.TemplateID] = true
			}
		}
		t.Logf("descriptions=%d kinds=%v recognized=%d untyped_template=%d untagged=%d typed_ok=%d typed_failed=%d distinct_untyped_templates=%d",
			len(inputs), summary.kinds, summary.recognized, summary.unknown, summary.untagged,
			summary.success, summary.failed, len(unknownNames))
		return summary
	}
	for _, tt := range []struct {
		file         string
		total, typed int
	}{
		{"mainnet-outcome-meta.json", 349, 107}, {"testnet-outcome-meta.json", 854, 35},
	} {
		t.Run(tt.file, func(t *testing.T) {
			inputs := descriptionsFromSnapshot(t, tt.file)
			got := audit(t, inputs)
			if len(inputs) != tt.total || got.success != tt.typed || got.failed != 0 {
				t.Fatalf("historical fixture audit changed: %+v", got)
			}
		})
	}
	t.Run("settlement snapshots", func(t *testing.T) {
		names, err := filepath.Glob("../../experiments/hip4/settlements/*.json")
		if err != nil || len(names) != 4 {
			t.Fatalf("settlement fixtures: %v %v", names, err)
		}
		var inputs []fixtureDescription
		nulls := 0
		for _, name := range names {
			var report *SettledOutcome
			if err := json.Unmarshal(readDomainFixture(t, filepath.Join("settlements", filepath.Base(name))), &report); err != nil {
				t.Fatal(err)
			}
			if report == nil {
				nulls++
				continue
			}
			inputs = append(inputs, fixtureDescription{report.Spec.Name, report.Spec.Description})
			if q, ok := report.Question.Get(); ok {
				inputs = append(inputs, fixtureDescription{q.Name, q.Description})
			}
		}
		got := audit(t, inputs)
		if nulls != 1 || len(inputs) != 5 || got.success != 1 {
			t.Fatalf("settlement audit changed: %+v null responses=%d", got, nulls)
		}
	})
}

func FuzzDescriptionExtraction(f *testing.F) {
	f.Add("template:binaryPrice", binaryFixtureDescription)
	f.Add("template:sportsContestResult", sportsFixtureDescription)
	f.Add("template:future", "x:a:b|x:|\xff|")
	f.Add("text", "")
	f.Fuzz(func(t *testing.T, name, raw string) {
		d := ParseDescription(name, raw)
		if d.Raw != raw || d.Name != name || !reflect.DeepEqual(d, ParseDescription(name, raw)) {
			t.Fatal("description preservation or determinism failed")
		}
		parts := strings.Split(raw, "|")
		last := -1
		for _, field := range d.Fields {
			if field.Segment <= last || field.Segment >= len(parts) ||
				parts[field.Segment] != field.Key+":"+field.Value || strings.Contains(field.Key, ":") {
				t.Fatal("field order or exact first-colon split failed")
			}
			last = field.Segment
		}
		_, _ = d.BinaryPrice()
	})
}

func FuzzDescriptionBinaryPrice(f *testing.F) {
	f.Add("123.400", "90", "20261214-2100")
	f.Add("0.00000000000000000001", "18446744073709551615", "20240229-0000")
	f.Add("NaN", "-1", "20261214-2600")
	f.Fuzz(func(t *testing.T, threshold, seconds, timestamp string) {
		raw := "perp:xyz:XYZ100|threshold:" + threshold + "|seconds:" + seconds + "|time:" + timestamp
		d := ParseDescription("template:binaryPrice", raw)
		got, err := d.BinaryPrice()
		if err != nil || strings.ContainsAny(threshold+seconds+timestamp, "|") {
			return
		}
		window, ok := got.WindowSeconds.Get()
		wantWindow, parseErr := jsonUintForDescriptionTest(seconds)
		if !ok || parseErr != nil || got.Threshold.String() != threshold || window != wantWindow ||
			got.TimeUTC.Format("20060102-1504") != timestamp || got.TimeUTC.Location() != time.UTC {
			t.Fatal("typed values changed precision or meaning")
		}
	})
}

func jsonUintForDescriptionTest(raw string) (uint64, error) {
	// JSON does not permit leading zeros, while the SDK keeps legacy spellings.
	raw = strings.TrimLeft(raw, "0")
	if raw == "" {
		raw = "0"
	}
	var value uint64
	err := json.Unmarshal([]byte(raw), &value)
	return value, err
}

func BenchmarkOutcomeDescription(b *testing.B) {
	for _, tt := range []struct{ label, name, raw string }{
		{"binary", "template:binaryPrice", binaryFixtureDescription},
		{"sports", "template:sportsContestResult", sportsFixtureDescription},
		{"large-malformed", "template:future", strings.Repeat("malformed|", 8192)},
	} {
		b.Run(tt.label, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(tt.raw)))
			for b.Loop() {
				_ = ParseDescription(tt.name, tt.raw)
			}
		})
	}
	b.Run("typed-binary", func(b *testing.B) {
		b.ReportAllocs()
		d := ParseDescription("template:binaryPrice", binaryFixtureDescription)
		for b.Loop() {
			_, _ = d.BinaryPrice()
		}
	})
	b.Run("historical-batch", func(b *testing.B) {
		b.ReportAllocs()
		inputs := descriptionsFromSnapshot(b, "mainnet-outcome-meta.json")
		inputs = append(inputs, descriptionsFromSnapshot(b, "testnet-outcome-meta.json")...)
		for b.Loop() {
			for _, input := range inputs {
				_ = ParseDescription(input.name, input.raw)
			}
		}
	})
}

func TestDescriptionWindowUint64Boundary(t *testing.T) {
	d := ParseDescription("template:binaryPrice", "perp:o|threshold:1|time:20261214-2100|seconds:18446744073709551615")
	value, err := d.BinaryPrice()
	window, ok := value.WindowSeconds.Get()
	if err != nil || !ok || window != math.MaxUint64 {
		t.Fatalf("window=%d present=%v error=%v", window, ok, err)
	}
}
