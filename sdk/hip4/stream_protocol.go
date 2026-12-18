package hip4

import (
	"encoding/json"
	"fmt"
)

const (
	streamMethodSubscribe   = "subscribe"
	streamMethodUnsubscribe = "unsubscribe"

	streamChannelL2Book = "l2Book"
	streamChannelAck    = "subscriptionResponse"
	streamChannelPong   = "pong"
	streamChannelError  = "error"
)

type streamSubscription struct {
	Type string `json:"type"`
	Coin Coin   `json:"coin"`
}

type streamRequest struct {
	Method       string             `json:"method"`
	Subscription streamSubscription `json:"subscription"`
}

type streamEnvelope struct {
	Channel string
	Data    json.RawMessage
}

// encodeBookSubscription constructs a native HIP-4
// order book subscription or unsubscription message.
func encodeBookSubscription(
	method string,
	encoding OutcomeEncoding,
) ([]byte, error) {
	switch method {
	case streamMethodSubscribe, streamMethodUnsubscribe:
	default:
		return nil, fmt.Errorf("unsupported subscription method")
	}

	coin, err := encoding.Coin()
	if err != nil {
		return nil, err
	}

	return json.Marshal(streamRequest{
		Method: method,
		Subscription: streamSubscription{
			Type: streamChannelL2Book,
			Coin: coin,
		},
	})
}

// decodeStreamEnvelope validates the outer message
// before channel-specific payload decoding.
func decodeStreamEnvelope(
	data []byte,
) (streamEnvelope, error) {
	var envelope streamEnvelope

	err := decodeDomainObject(
		data,
		requiredField("channel", &envelope.Channel),
		optionalField("data", &envelope.Data),
	)
	if err != nil {
		return streamEnvelope{}, err
	}

	if envelope.Channel == "" {
		return streamEnvelope{},
			modelError("channel", "empty stream channel")
	}

	return envelope, nil
}

// encodeStreamHeartbeat returns the application-level
// heartbeat required by Hyperliquid.
func encodeStreamHeartbeat() ([]byte, error) {
	return json.Marshal(struct {
		Method string `json:"method"`
	}{
		Method: "ping",
	})
}
