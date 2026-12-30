package hip4

import (
	"testing"
)

func TestEncodeBookSubscription(t *testing.T) {
	tests := []struct {
		method string
		want   string
	}{
		{
			streamMethodSubscribe,
			`{"method":"subscribe","subscription":{"type":"l2Book","coin":"#110741"}}`,
		},
		{
			streamMethodUnsubscribe,
			`{"method":"unsubscribe","subscription":{"type":"l2Book","coin":"#110741"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			data, err := encodeBookSubscription(
				tt.method,
				OutcomeEncoding(110741),
			)
			if err != nil {
				t.Fatal(err)
			}

			if string(data) != tt.want {
				t.Fatalf("unexpected message: %s", data)
			}
		})
	}
}

func TestEncodeBookSubscriptionInvalid(t *testing.T) {
	if _, err := encodeBookSubscription(
		streamMethodSubscribe,
		OutcomeEncoding(110742),
	); err == nil {
		t.Fatal("expected invalid outcome encoding error")
	}

	if _, err := encodeBookSubscription(
		"unknown",
		OutcomeEncoding(110741),
	); err == nil {
		t.Fatal("expected invalid method error")
	}
}

func TestDecodeStreamEnvelope(t *testing.T) {
	data := []byte(`{
		"channel":"l2Book",
		"data":{
			"coin":"#110741",
			"time":1797501956581,
			"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]
		}
	}`)

	envelope, err := decodeStreamEnvelope(data)
	if err != nil {
		t.Fatal(err)
	}

	if envelope.Channel != streamChannelL2Book {
		t.Fatal("incorrect channel")
	}

	if len(envelope.Data) == 0 {
		t.Fatal("missing payload")
	}
}

func TestDecodeStreamEnvelopeInvalid(t *testing.T) {
	tests := []string{
		`null`,
		`[]`,
		`{}`,
		`{"channel":null}`,
		`{"channel":123}`,
		`{"channel":""}`,
		`{"channel":"l2Book","channel":"pong"}`,
		`{"channel":"l2Book","data":{},"data":{}}`,
		`{"channel":"l2Book"} {}`,
		`{"channel":`,
	}

	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			if _, err := decodeStreamEnvelope(
				[]byte(input),
			); err == nil {
				t.Fatal("expected invalid envelope error")
			}
		})
	}
}

func TestEncodeStreamHeartbeat(t *testing.T) {
	data, err := encodeStreamHeartbeat()
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != `{"method":"ping"}` {
		t.Fatalf("unexpected heartbeat: %s", data)
	}
}

func TestDecodeStreamHeartbeatResponse(t *testing.T) {
	envelope, err := decodeStreamEnvelope(
		[]byte(`{"channel":"pong"}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	if envelope.Channel != streamChannelPong {
		t.Fatal("expected pong channel")
	}
}
