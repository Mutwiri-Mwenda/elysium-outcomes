package hip4

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func TestPreparedRequestFixedEndpoints(t *testing.T) {
	tests := []struct {
		operation string
		weight    int
	}{
		{OperationL2Book, 2},
		{OperationSpotClearinghouseState, 2},
		{OperationOutcomeMeta, 20},
		{OperationSettledOutcome, 20},
		{OperationSpotMetaAndAssetCtxs, 20},
		{OperationOutcomeTemplates, 20},
		{OperationOutcomeDeployerLimits, 20},
	}

	for _, tt := range tests {
		t.Run(tt.operation, func(t *testing.T) {
			request, err := prepareWeightedReadRequest(
				tt.operation,
				map[string]any{
					"type": tt.operation,
				},
				DefaultRateLimitConfig(),
			)

			if err != nil {
				t.Fatal(err)
			}

			if request == nil {
				t.Fatal("missing prepared request")
			}

			if request.operation != tt.operation {
				t.Fatal("operation mismatch")
			}

			if request.weight != tt.weight {
				t.Fatalf(
					"weight=%d want=%d",
					request.weight,
					tt.weight,
				)
			}

			actualType, err := extractRequestType(
				request.payload,
			)

			if err != nil {
				t.Fatal(err)
			}

			if actualType != tt.operation {
				t.Fatal("serialized type mismatch")
			}
		})
	}
}

func TestPreparedRequestUnsupportedEndpoints(t *testing.T) {
	tests := []struct {
		operation string
		expected  error
	}{
		{
			"unknownEndpoint",
			ErrUnknownEndpointWeight,
		},
		{
			OperationRecentTrades,
			ErrDynamicEndpointWeight,
		},
	}

	for _, tt := range tests {
		t.Run(tt.operation, func(t *testing.T) {
			request, err := prepareWeightedReadRequest(
				tt.operation,
				map[string]string{
					"type": tt.operation,
				},
				DefaultRateLimitConfig(),
			)

			if request != nil {
				t.Fatal("unsupported request accepted")
			}

			if !errors.Is(err, tt.expected) {
				t.Fatalf(
					"error=%v want=%v",
					err,
					tt.expected,
				)
			}

			if isRetryable(err) {
				t.Fatal("unsupported request is retryable")
			}
		})
	}
}

func TestPreparedRequestInvalidJSONStructure(t *testing.T) {
	tests := []struct {
		name    string
		payload string
	}{
		{"empty", ""},
		{"null", "null"},
		{"array", `[]`},
		{"number", `123`},
		{"boolean", `true`},
		{"string", `"l2Book"`},
		{"incomplete object", `{"type":"l2Book"`},
		{"invalid value", `{"type":}`},
		{"trailing object", `{"type":"l2Book"}{}`},
		{"trailing number", `{"type":"l2Book"}123`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requestType, err := extractRequestType(
				json.RawMessage(tt.payload),
			)

			if requestType != "" {
				t.Fatal("invalid JSON returned request type")
			}

			if !errors.Is(
				err,
				ErrInvalidReadRequest,
			) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestPreparedRequestInvalidType(t *testing.T) {
	tests := []struct {
		name     string
		payload  string
		expected error
	}{
		{
			"missing",
			`{"coin":"#14911"}`,
			ErrMissingRequestType,
		},
		{
			"empty",
			`{"type":""}`,
			ErrInvalidRequestType,
		},
		{
			"whitespace",
			`{"type":" "}`,
			ErrInvalidRequestType,
		},
		{
			"leading whitespace",
			`{"type":" l2Book"}`,
			ErrInvalidRequestType,
		},
		{
			"trailing whitespace",
			`{"type":"l2Book "}`,
			ErrInvalidRequestType,
		},
		{
			"null",
			`{"type":null}`,
			ErrInvalidRequestType,
		},
		{
			"number",
			`{"type":20}`,
			ErrInvalidRequestType,
		},
		{
			"boolean",
			`{"type":true}`,
			ErrInvalidRequestType,
		},
		{
			"object",
			`{"type":{}}`,
			ErrInvalidRequestType,
		},
		{
			"array",
			`{"type":[]}`,
			ErrInvalidRequestType,
		},
		{
			"uppercase key",
			`{"TYPE":"l2Book"}`,
			ErrInvalidRequestType,
		},
		{
			"mixed case key",
			`{"Type":"l2Book"}`,
			ErrInvalidRequestType,
		},
		{
			"case alias",
			`{"type":"l2Book","TYPE":"outcomeMeta"}`,
			ErrInvalidRequestType,
		},
		{
			"nested type only",
			`{"data":{"type":"l2Book"}}`,
			ErrMissingRequestType,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request, err := prepareWeightedReadRequest(
				OperationL2Book,
				json.RawMessage(tt.payload),
				DefaultRateLimitConfig(),
			)

			if request != nil {
				t.Fatal("invalid request accepted")
			}

			if !errors.Is(err, tt.expected) {
				t.Fatalf(
					"error=%v want=%v",
					err,
					tt.expected,
				)
			}

			if !errors.Is(
				err,
				ErrInvalidReadRequest,
			) {
				t.Fatal("validation error identity lost")
			}

			if isRetryable(err) {
				t.Fatal("invalid request is retryable")
			}
		})
	}
}

func TestPreparedRequestDuplicateFields(t *testing.T) {
	tests := []string{
		`{"type":"l2Book","type":"outcomeMeta"}`,
		`{"type":"l2Book","type":"l2Book"}`,
		`{"type":"l2Book","ty\u0070e":"outcomeMeta"}`,
		`{"type":"l2Book","coin":"#10","coin":"#20"}`,
	}

	for i, payload := range tests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			request, err := prepareWeightedReadRequest(
				OperationL2Book,
				json.RawMessage(payload),
				DefaultRateLimitConfig(),
			)

			if request != nil {
				t.Fatal("duplicate fields accepted")
			}

			if !errors.Is(
				err,
				ErrDuplicateRequestField,
			) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestPreparedRequestOperationMismatch(t *testing.T) {
	tests := []struct {
		operation   string
		requestType string
	}{
		{
			OperationL2Book,
			OperationOutcomeMeta,
		},
		{
			OperationOutcomeMeta,
			OperationL2Book,
		},
		{
			OperationL2Book,
			OperationRecentTrades,
		},
		{
			OperationL2Book,
			"unknownEndpoint",
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.operation+"/"+tt.requestType,
			func(t *testing.T) {
				request, err := prepareWeightedReadRequest(
					tt.operation,
					map[string]string{
						"type": tt.requestType,
					},
					DefaultRateLimitConfig(),
				)

				if request != nil {
					t.Fatal("mismatched request accepted")
				}

				if !errors.Is(
					err,
					ErrOperationMismatch,
				) {
					t.Fatalf("unexpected error: %v", err)
				}
			},
		)
	}
}

func TestPreparedRequestInvalidOperation(t *testing.T) {
	for _, operation := range []string{
		"",
		" ",
		" l2Book",
		"l2Book ",
	} {
		request, err := prepareWeightedReadRequest(
			operation,
			map[string]string{
				"type": OperationL2Book,
			},
			DefaultRateLimitConfig(),
		)

		if request != nil {
			t.Fatal("invalid operation accepted")
		}

		if !errors.Is(
			err,
			ErrInvalidRequestType,
		) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestPreparedRequestBurstCapacity(t *testing.T) {
	config := DefaultRateLimitConfig()
	config.BurstWeight = 10

	request, err := prepareWeightedReadRequest(
		OperationOutcomeMeta,
		map[string]string{
			"type": OperationOutcomeMeta,
		},
		config,
	)

	if request != nil {
		t.Fatal("impossible admission accepted")
	}

	if !errors.Is(
		err,
		ErrRequestWeightExceedsBurst,
	) {
		t.Fatalf("unexpected error: %v", err)
	}

	request, err = prepareWeightedReadRequest(
		OperationL2Book,
		map[string]string{
			"type": OperationL2Book,
		},
		config,
	)

	if err != nil {
		t.Fatal(err)
	}

	if request.weight != 2 {
		t.Fatal("incorrect lightweight request weight")
	}
}

func TestPreparedRequestExactBurstBoundary(t *testing.T) {
	config := DefaultRateLimitConfig()
	config.BurstWeight = 20

	request, err := prepareWeightedReadRequest(
		OperationOutcomeMeta,
		map[string]string{
			"type": OperationOutcomeMeta,
		},
		config,
	)

	if err != nil {
		t.Fatal(err)
	}

	if request.weight != config.BurstWeight {
		t.Fatal("incorrect boundary weight")
	}
}

func TestPreparedRequestInvalidConfiguration(t *testing.T) {
	config := DefaultRateLimitConfig()
	config.BurstWeight = 0

	request, err := prepareWeightedReadRequest(
		OperationL2Book,
		map[string]string{
			"type": OperationL2Book,
		},
		config,
	)

	if request != nil {
		t.Fatal("invalid configuration accepted")
	}

	if !errors.Is(
		err,
		ErrInvalidRateLimitConfig,
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPreparedRequestSerializationFailure(t *testing.T) {
	request, err := prepareWeightedReadRequest(
		OperationL2Book,
		map[string]any{
			"type": OperationL2Book,
			"data": make(chan int),
		},
		DefaultRateLimitConfig(),
	)

	if request != nil {
		t.Fatal("unserializable payload accepted")
	}

	var transportError *TransportError

	if !errors.As(err, &transportError) {
		t.Fatalf("unexpected error: %v", err)
	}

	if transportError.Kind != TransportErrorRequest {
		t.Fatal("incorrect serialization error kind")
	}

	if isRetryable(err) {
		t.Fatal("serialization failure is retryable")
	}
}

func TestPreparedRequestMapIsolation(t *testing.T) {
	payload := map[string]any{
		"type": OperationL2Book,
		"coin": "#14911",
		"data": map[string]string{
			"value": "original",
		},
	}

	request, err := prepareWeightedReadRequest(
		OperationL2Book,
		payload,
		DefaultRateLimitConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	original := bytes.Clone(request.payload)

	payload["type"] = OperationOutcomeMeta
	payload["coin"] = "#99999"

	payload["data"].(map[string]string)["value"] =
		"modified"

	if !bytes.Equal(original, request.payload) {
		t.Fatal("prepared payload was modified")
	}

	if request.weight != 2 {
		t.Fatal("prepared weight was modified")
	}

	actualType, err := extractRequestType(
		request.payload,
	)

	if err != nil {
		t.Fatal(err)
	}

	if actualType != OperationL2Book {
		t.Fatal("prepared operation was modified")
	}
}

func TestPreparedRequestRawMessageIsolation(t *testing.T) {
	payload := json.RawMessage(
		`{"type":"l2Book","coin":"#14911"}`,
	)

	request, err := prepareWeightedReadRequest(
		OperationL2Book,
		payload,
		DefaultRateLimitConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	original := bytes.Clone(request.payload)

	for i := range payload {
		payload[i] = 'x'
	}

	if !bytes.Equal(original, request.payload) {
		t.Fatal("prepared request aliases caller bytes")
	}
}

type countingRequestMarshaler struct {
	calls atomic.Int64
}

func (m *countingRequestMarshaler) MarshalJSON() (
	[]byte,
	error,
) {
	m.calls.Add(1)

	return []byte(
		`{"type":"l2Book","coin":"#14911"}`,
	), nil
}

func TestPreparedRequestSingleSerialization(t *testing.T) {
	payload := &countingRequestMarshaler{}

	request, err := prepareWeightedReadRequest(
		OperationL2Book,
		payload,
		DefaultRateLimitConfig(),
	)

	if err != nil {
		t.Fatal(err)
	}

	for range 100 {
		actualType, err := extractRequestType(
			request.payload,
		)

		if err != nil {
			t.Fatal(err)
		}

		if actualType != OperationL2Book {
			t.Fatal("incorrect prepared request type")
		}
	}

	if payload.calls.Load() != 1 {
		t.Fatalf(
			"serialization calls=%d want=1",
			payload.calls.Load(),
		)
	}
}

func TestPreparedRequestNoAdmissionSideEffects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limiter := newOwnershipTestLimiter(
			t,
			DefaultRateLimitConfig(),
		)

		before := requireAdmissionSnapshot(
			t,
			limiter.controller,
		)

		for range 100 {
			request, err := prepareWeightedReadRequest(
				OperationL2Book,
				map[string]string{
					"type": OperationL2Book,
				},
				limiter.Config(),
			)

			if err != nil || request == nil {
				t.Fatalf("preparation failed: %v", err)
			}

			request, err = prepareWeightedReadRequest(
				OperationL2Book,
				map[string]string{
					"type": OperationOutcomeMeta,
				},
				limiter.Config(),
			)

			if request != nil ||
				!errors.Is(err, ErrOperationMismatch) {
				t.Fatal("mismatched request accepted")
			}
		}

		after := requireAdmissionSnapshot(
			t,
			limiter.controller,
		)

		if before != after {
			t.Fatalf(
				"preparation changed admission state: "+
					"before=%+v after=%+v",
				before,
				after,
			)
		}
	})
}

func TestPreparedRequestConcurrentPreparation(t *testing.T) {
	const workers = 1000

	config := DefaultRateLimitConfig()

	var wg sync.WaitGroup
	var completed atomic.Int64

	for i := range workers {
		wg.Add(1)

		go func(i int) {
			defer wg.Done()

			operation := OperationL2Book
			expectedWeight := 2

			if i%2 == 0 {
				operation = OperationOutcomeMeta
				expectedWeight = 20
			}

			request, err := prepareWeightedReadRequest(
				operation,
				map[string]any{
					"type": operation,
					"id":   i,
				},
				config,
			)

			if err != nil {
				t.Error(err)
				return
			}

			if request.weight != expectedWeight {
				t.Error("incorrect concurrent weight")
				return
			}

			var decoded struct {
				Type string `json:"type"`
				ID   int    `json:"id"`
			}

			if err := json.Unmarshal(
				request.payload,
				&decoded,
			); err != nil {
				t.Error(err)
				return
			}

			if decoded.Type != operation ||
				decoded.ID != i {
				t.Error("request isolation violated")
				return
			}

			completed.Add(1)
		}(i)
	}

	wg.Wait()

	if completed.Load() != workers {
		t.Fatalf(
			"completed=%d want=%d",
			completed.Load(),
			workers,
		)
	}
}

func TestPreparedRequestErrorContracts(t *testing.T) {
	err := &RequestValidationError{
		Reason: ErrOperationMismatch,
	}

	if !errors.Is(err, ErrInvalidReadRequest) {
		t.Fatal("generic error identity lost")
	}

	if !errors.Is(err, ErrOperationMismatch) {
		t.Fatal("specific error identity lost")
	}

	if errors.Unwrap(err) != ErrOperationMismatch {
		t.Fatal("underlying reason lost")
	}

	var validationError *RequestValidationError

	if !errors.As(err, &validationError) {
		t.Fatal("typed error identity lost")
	}

	if err.Error() == "" {
		t.Fatal("empty error message")
	}

	if isRetryable(err) {
		t.Fatal("validation error is retryable")
	}

	var nilError *RequestValidationError

	if nilError.Error() != ErrInvalidReadRequest.Error() {
		t.Fatal("unexpected nil error message")
	}

	if nilError.Unwrap() != nil {
		t.Fatal("nil error returned cause")
	}

	emptyError := &RequestValidationError{}

	if emptyError.Error() != ErrInvalidReadRequest.Error() {
		t.Fatal("unexpected empty error message")
	}
}

func TestPreparedRequestErrorSanitization(t *testing.T) {
	const secret = "sensitive-request-value"

	payload := map[string]string{
		"type": OperationOutcomeMeta,
		"data": secret,
	}

	request, err := prepareWeightedReadRequest(
		OperationL2Book,
		payload,
		DefaultRateLimitConfig(),
	)

	if request != nil || err == nil {
		t.Fatal("expected validation failure")
	}

	if strings.Contains(err.Error(), secret) {
		t.Fatal("validation error leaked request payload")
	}
}

func TestPreparedRequestValidJSONVariations(t *testing.T) {
	tests := []string{
		`{"type":"l2Book"}`,
		` { "type" : "l2Book" } `,
		`{"coin":"#14911","type":"l2Book"}`,
		`{"ty\u0070e":"l2Book"}`,
		`{"type":"l2\u0042ook"}`,
		`{"type":"l2Book","data":{"type":"outcomeMeta"}}`,
		`{"type":"l2Book","data":[1,true,null,{}]}`,
	}

	for i, payload := range tests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			request, err := prepareWeightedReadRequest(
				OperationL2Book,
				json.RawMessage(payload),
				DefaultRateLimitConfig(),
			)

			if err != nil {
				t.Fatal(err)
			}

			if request.weight != 2 {
				t.Fatal("incorrect request weight")
			}
		})
	}
}

func FuzzPreparedRequest(f *testing.F) {
	seeds := []string{
		`{"type":"l2Book"}`,
		`{"type":"outcomeMeta"}`,
		`{"type":"recentTrades"}`,
		`{"type":"l2Book","type":"outcomeMeta"}`,
		`{"TYPE":"l2Book"}`,
		`{"type":null}`,
		`{"type":[]}`,
		`{"type":{}}`,
		`null`,
		`[]`,
		`{}`,
		``,
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {
		request, err := prepareWeightedReadRequest(
			OperationL2Book,
			json.RawMessage(input),
			DefaultRateLimitConfig(),
		)

		if err != nil {
			if request != nil {
				t.Fatal("error returned with prepared request")
			}

			return
		}

		if request == nil {
			t.Fatal("successful preparation returned nil")
		}

		if !json.Valid(request.payload) {
			t.Fatal("prepared request contains invalid JSON")
		}

		if request.operation != OperationL2Book {
			t.Fatal("operation identity violated")
		}

		if request.weight != 2 {
			t.Fatal("weight identity violated")
		}

		var decoded map[string]json.RawMessage

		if err := json.Unmarshal(
			request.payload,
			&decoded,
		); err != nil {
			t.Fatal(err)
		}

		var requestType string

		if err := json.Unmarshal(
			decoded["type"],
			&requestType,
		); err != nil {
			t.Fatal(err)
		}

		if requestType != OperationL2Book {
			t.Fatal("payload identity violated")
		}
	})
}
