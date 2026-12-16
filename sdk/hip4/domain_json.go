package hip4

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// ErrInvalidDomainModel identifies a malformed domain value or wire model.
var ErrInvalidDomainModel = errors.New("invalid HIP-4 domain model")

// ModelError describes a structural or value error without retaining input data.
type ModelError struct {
	// Path locates the invalid field or array element; empty refers to the root.
	Path string
	// Reason describes the structural or value constraint that failed.
	Reason string
}

// Error returns the contextual diagnostic for this failure.
func (e *ModelError) Error() string {
	if e.Path == "" {
		return ErrInvalidDomainModel.Error() + ": " + e.Reason
	}
	return ErrInvalidDomainModel.Error() + " at " + e.Path + ": " + e.Reason
}

// Unwrap exposes ErrInvalidDomainModel for errors.Is.
func (e *ModelError) Unwrap() error { return ErrInvalidDomainModel }

func modelError(path, reason string) error {
	return &ModelError{Path: path, Reason: reason}
}

func modelAt(path string, err error) error {
	var child *ModelError
	if !errors.As(err, &child) {
		return modelError(path, "invalid JSON value")
	}
	if child.Path != "" {
		if path != "" && !strings.HasPrefix(child.Path, "[") {
			path += "."
		}
		path += child.Path
	}
	return modelError(path, child.Reason)
}

type domainField struct {
	name     string
	target   any
	required bool
}

func requiredField(name string, target any) domainField {
	return domainField{name, target, true}
}

func optionalField(name string, target any) domainField {
	return domainField{name, target, false}
}

// Decode into a fresh target. Exact JSON keys are matched, and recognized
// duplicates are rejected before they can override previous values.
func decodeDomainObject(data []byte, fields ...domainField) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return modelError("", "expected JSON object")
	}

	var seen uint64
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok {
			return modelError("", "invalid object member")
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return modelError("", "invalid object value")
		}

		for i, field := range fields {
			if name != field.name {
				continue
			}
			bit := uint64(1) << i
			if seen&bit != 0 {
				return modelError(field.name, "duplicate field")
			}
			seen |= bit
			if field.required && isJSONNull(raw) {
				return modelError(field.name, "null is not allowed")
			}
			if err := json.Unmarshal(raw, field.target); err != nil {
				return modelAt(field.name, err)
			}
			break
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return modelError("", "invalid object ending")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return modelError("", "unexpected data after object")
	}
	for i, field := range fields {
		if field.required && seen&(uint64(1)<<i) == 0 {
			return modelError(field.name, "required field is missing")
		}
	}
	return nil
}

func isJSONNull(data []byte) bool { return bytes.Equal(bytes.TrimSpace(data), []byte("null")) }

func decodeDomainPair(data []byte, first, second any) error {
	var parts []json.RawMessage
	if err := json.Unmarshal(data, &parts); err != nil || len(parts) != 2 {
		return modelError("", "expected two-element array")
	}
	for i, target := range []any{first, second} {
		path := []string{"[0]", "[1]"}[i]
		if isJSONNull(parts[i]) {
			return modelError(path, "null is not allowed")
		}
		if err := json.Unmarshal(parts[i], target); err != nil {
			return modelAt(path, err)
		}
	}
	return nil
}

// Optional retains the difference between an absent JSON field, null, and a
// value. Use the omitzero JSON tag for an optional struct field.
type Optional[T any] struct {
	value T
	state byte
}

const (
	optionalNull byte = iota + 1
	optionalValue
)

// Some constructs a present value. Reference-valued inputs keep their usual
// Go ownership semantics. Use Null for explicit null rather than a nil value.
func Some[T any](value T) Optional[T] { return Optional[T]{value: value, state: optionalValue} }

// Null constructs an explicitly null value.
func Null[T any]() Optional[T] { return Optional[T]{state: optionalNull} }

// IsZero reports whether the field is absent.
func (o Optional[T]) IsZero() bool { return o.state == 0 }

// IsNull reports whether the field was explicitly null.
func (o Optional[T]) IsNull() bool { return o.state == optionalNull }

// Get returns the value and whether it is present and non-null.
func (o Optional[T]) Get() (T, bool) { return o.value, o.state == optionalValue }

// MarshalJSON emits null for missing or explicit-null states and encodes a present value. Use omitzero on the containing field to omit the missing state.
func (o Optional[T]) MarshalJSON() ([]byte, error) {
	if value, ok := o.Get(); ok {
		data, err := json.Marshal(value)
		if err != nil {
			return nil, modelAt("", err)
		}
		if isJSONNull(data) {
			return nil, modelError("", "present value encodes as null")
		}
		return data, nil
	}
	return []byte("null"), nil
}

// UnmarshalJSON preserves explicit null separately from a decoded present value; omission is represented by the untouched zero state.
func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	if isJSONNull(data) {
		*o = Null[T]()
		return nil
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return modelAt("", err)
	}
	*o = Some(value)
	return nil
}
