package hip4

import "sync"

// RateLimiter coordinates request admission across
// clients sharing the same local rate-limit scope.
//
// A RateLimiter must not be copied after construction.
//
// Its coordination is process-local. It does not
// enforce a shared budget across separate processes
// or machines.
type RateLimiter struct {
	controller *admissionController
}

// NewRateLimiter constructs an independent rate-limit
// scope using the supplied configuration.
//
// Applications sharing an upstream rate-limit domain
// should reuse the same RateLimiter across clients.
func NewRateLimiter(
	config RateLimitConfig,
) (*RateLimiter, error) {
	controller, err := newAdmissionController(
		config,
	)

	if err != nil {
		return nil, err
	}

	return &RateLimiter{
		controller: controller,
	}, nil
}

func (r *RateLimiter) validate() error {
	if r == nil || r.controller == nil {
		return ErrAdmissionUnavailable
	}

	return r.controller.validate()
}

// Config returns a copy of the limiter configuration.
//
// An uninitialized limiter returns a zero configuration.
func (r *RateLimiter) Config() RateLimitConfig {
	if r.validate() != nil {
		return RateLimitConfig{}
	}

	return r.controller.Config()
}

var (
	defaultRateLimiterOnce sync.Once
	defaultRateLimiter     *RateLimiter
	defaultRateLimiterErr  error
)

// getDefaultRateLimiter returns the process-wide
// default rate-limit scope.
//
// Initialization occurs at most once, even when
// multiple clients are constructed concurrently.
func getDefaultRateLimiter() (*RateLimiter, error) {
	defaultRateLimiterOnce.Do(func() {
		defaultRateLimiter,
			defaultRateLimiterErr = NewRateLimiter(
			DefaultRateLimitConfig(),
		)
	})

	return defaultRateLimiter, defaultRateLimiterErr
}
