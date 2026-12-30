package hip4

import "golang.org/x/time/rate"

func newTestStreamClient(
	cfg StreamConfig,
) (*StreamClient, error) {
	client, err := NewStreamClient(cfg)
	if err != nil {
		return nil, err
	}

	admission, err := newStreamAdmission()
	if err != nil {
		return nil, err
	}

	// Disable rate exhaustion in unrelated transport
	// tests while retaining concurrency limits.
	admission.connectionRate = rate.NewLimiter(
		rate.Inf,
		defaultStreamConnectionBurst,
	)

	admission.messageRate = rate.NewLimiter(
		rate.Inf,
		defaultStreamMessageBurst,
	)

	client.admission = admission

	return client, nil
}
