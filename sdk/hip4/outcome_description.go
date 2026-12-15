package hip4

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type DescriptionKind string

const (
	DescriptionEmpty      DescriptionKind = "empty"
	DescriptionPlainText  DescriptionKind = "plainText"
	DescriptionStructured DescriptionKind = "structured"
	DescriptionPartial    DescriptionKind = "partial"
	DescriptionMalformed  DescriptionKind = "malformed"
	DescriptionUnknown    DescriptionKind = "unknownFormat"
)

type DescriptionIssueCode string

const (
	DescriptionMissingSeparator DescriptionIssueCode = "missingSeparator"
	DescriptionInvalidKey       DescriptionIssueCode = "invalidKey"
	DescriptionInvalidUTF8      DescriptionIssueCode = "invalidUTF8"
	DescriptionDuplicateKey     DescriptionIssueCode = "duplicateKey"
	DescriptionMissingTemplate  DescriptionIssueCode = "missingTemplateID"
)

// DescriptionIssue identifies a zero-based pipe-delimited segment. Segment -1
// refers to the metadata name rather than the description.
type DescriptionIssue struct {
	Segment int
	Code    DescriptionIssueCode
}

// DescriptionField retains a valid key/value occurrence in its source order.
type DescriptionField struct {
	Segment int
	Key     string
	Value   string
}

// OutcomeDescription retains original text whether or not it can be interpreted.
type OutcomeDescription struct {
	Name       string
	Raw        string
	TemplateID string
	Kind       DescriptionKind
	Fields     []DescriptionField
	Issues     []DescriptionIssue
}

// ParseDescription accepts either an outcome name and description or a question
// name and description. It preserves repeated fields and leaves typed
// interpretation to the caller. Raw includes every malformed segment.
func ParseDescription(name, raw string) OutcomeDescription {
	result := OutcomeDescription{Name: name, Raw: raw}
	if template, ok := strings.CutPrefix(name, "template:"); ok {
		result.TemplateID = template
		if template == "" {
			result.Issues = append(result.Issues, DescriptionIssue{-1, DescriptionMissingTemplate})
		}
	}
	if raw == "" {
		result.Kind = DescriptionEmpty
		return result
	}
	multi := strings.Contains(raw, "|")
	if !multi && !strings.Contains(raw, ":") && utf8.ValidString(raw) {
		result.Kind = DescriptionPlainText
		return result
	}

	seen := make(map[string]struct{})
	malformed, unknown := false, false
	for segment, rest := 0, raw; ; segment++ {
		part, next, more := strings.Cut(rest, "|")
		key, value, colon := strings.Cut(part, ":")
		var issue DescriptionIssueCode
		switch {
		case !utf8.ValidString(part):
			issue = DescriptionInvalidUTF8
		case !colon:
			issue = DescriptionMissingSeparator
		case key == "" || strings.ContainsFunc(key, invalidDescriptionKeyRune):
			issue = DescriptionInvalidKey
			// A lone colon in prose does not establish a structured schema.
			unknown = !multi && key != ""
		default:
			result.Fields = append(result.Fields, DescriptionField{segment, key, value})
			if _, duplicate := seen[key]; duplicate {
				result.Issues = append(result.Issues, DescriptionIssue{segment, DescriptionDuplicateKey})
			}
			seen[key] = struct{}{}
		}
		if issue != "" {
			result.Issues = append(result.Issues, DescriptionIssue{segment, issue})
			malformed = true
		}
		if !more {
			break
		}
		rest = next
	}

	switch {
	case unknown:
		result.Kind = DescriptionUnknown
	case len(result.Fields) == 0:
		result.Kind = DescriptionMalformed
	case malformed:
		result.Kind = DescriptionPartial
	default:
		result.Kind = DescriptionStructured
	}
	return result
}

func invalidDescriptionKeyRune(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }

var ErrUnsupportedDescriptionTemplate = errors.New("unsupported HIP-4 description template")

// BinaryPriceDescription contains the documented binaryPrice keyword values.
// TimeUTC is the template time and marks the end of the documented averaging
// window when WindowSeconds is present. It is not a settlement timestamp.
type BinaryPriceDescription struct {
	Perp             Coin
	Threshold        Decimal
	TimeUTC          time.Time
	PriceDescription Optional[string]
	WindowSeconds    Optional[uint64]
}

// BinaryPrice interprets the binaryPrice template only. The older observed
// three-key variant retains its absent price description and window.
func (d OutcomeDescription) BinaryPrice() (BinaryPriceDescription, error) {
	if d.TemplateID != "binaryPrice" {
		return BinaryPriceDescription{}, ErrUnsupportedDescriptionTemplate
	}
	if d.Kind != DescriptionStructured {
		return BinaryPriceDescription{}, modelError("description", "expected structured binaryPrice fields")
	}

	fields := make(map[string]string, 5)
	for _, field := range d.Fields {
		switch field.Key {
		case "perp", "threshold", "time", "priceDescription", "seconds":
			if _, duplicate := fields[field.Key]; duplicate {
				return BinaryPriceDescription{}, modelError(field.Key, "ambiguous duplicate template field")
			}
			fields[field.Key] = field.Value
		}
	}
	for _, key := range []string{"perp", "threshold", "time"} {
		value, present := fields[key]
		if !present {
			return BinaryPriceDescription{}, modelError(key, "required template field is missing")
		}
		if value == "" {
			return BinaryPriceDescription{}, modelError(key, "required template field is empty")
		}
	}

	threshold := Decimal(fields["threshold"])
	if strings.HasPrefix(string(threshold), "-") || threshold.Validate() != nil {
		return BinaryPriceDescription{}, modelError("threshold", "expected nonnegative fixed-point decimal text")
	}
	rawTime := fields["time"]
	if len(rawTime) != 13 || rawTime[8] != '-' ||
		!isDecimalDigits(rawTime[:8]) || !isDecimalDigits(rawTime[9:]) {
		return BinaryPriceDescription{}, modelError("time", "expected a UTC YYYYMMDD-HHMM timestamp")
	}
	utc, err := time.Parse("20060102-1504", rawTime)
	if err != nil || utc.Year() == 0 {
		return BinaryPriceDescription{}, modelError("time", "expected a UTC YYYYMMDD-HHMM timestamp")
	}

	result := BinaryPriceDescription{Perp: Coin(fields["perp"]), Threshold: threshold, TimeUTC: utc}
	if value, present := fields["priceDescription"]; present {
		result.PriceDescription = Some(value)
	}
	if value, present := fields["seconds"]; present {
		if !isDecimalDigits(value) {
			return BinaryPriceDescription{}, modelError("seconds", "expected unsigned 64-bit number of seconds")
		}
		seconds, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return BinaryPriceDescription{}, modelError("seconds", "expected unsigned 64-bit number of seconds")
		}
		result.WindowSeconds = Some(seconds)
	}
	return result, nil
}
