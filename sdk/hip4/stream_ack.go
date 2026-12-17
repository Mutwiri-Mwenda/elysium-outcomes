package hip4

import "encoding/json"

type streamAcknowledgement struct {
	Method       string
	Subscription streamSubscription
}

func decodeStreamAcknowledgement(
	envelope streamEnvelope,
) (streamAcknowledgement, error) {
	var ack streamAcknowledgement

	if envelope.Channel != streamChannelAck {
		return ack, modelError(
			"channel",
			"expected subscription acknowledgement",
		)
	}

	var subscription struct {
		Type string
		Coin Coin
	}

	var rawSubscription json.RawMessage

	err := decodeDomainObject(
		envelope.Data,
		requiredField("method", &ack.Method),
		requiredField("subscription", &rawSubscription),
	)
	if err != nil {
		return ack, err
	}

	err = decodeDomainObject(
		rawSubscription,
		requiredField("type", &subscription.Type),
		requiredField("coin", &subscription.Coin),
	)
	if err != nil {
		return ack, err
	}

	switch ack.Method {
	case streamMethodSubscribe, streamMethodUnsubscribe:
	default:
		return ack, modelError(
			"method",
			"unsupported acknowledgement method",
		)
	}

	if subscription.Type != streamChannelL2Book {
		return ack, modelError(
			"subscription.type",
			"expected l2Book subscription",
		)
	}

	if _, _, err := DecodeOutcomeCoin(subscription.Coin); err != nil {
		return ack, modelError(
			"subscription.coin",
			"invalid outcome coin",
		)
	}

	ack.Subscription = streamSubscription{
		Type: subscription.Type,
		Coin: subscription.Coin,
	}

	return ack, nil
}
