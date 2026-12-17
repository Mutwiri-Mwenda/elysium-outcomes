package hip4

import "time"

const (
	// ProtocolRESTWeightPerMinute is the documented aggregate REST weight allowance used to validate local budgets.
	ProtocolRESTWeightPerMinute = 1200

	// DefaultWeightPerMinute is the conservative sustained refill allowance for the default shared scope.
	DefaultWeightPerMinute = 960
	// DefaultBurstWeight is the default immediate token capacity; sustained allowance plus burst stays below the protocol allowance.
	DefaultBurstWeight = 40

	// DefaultMaxConcurrentAttempts bounds simultaneously admitted HTTP attempts in the default scope.
	DefaultMaxConcurrentAttempts = 20
	// DefaultMaxQueuedAttempts bounds callers waiting for admission in the default scope.
	DefaultMaxQueuedAttempts = 100

	// DefaultMinSharedCooldown is the minimum shared pause after an upstream throttle.
	DefaultMinSharedCooldown = time.Second
	// DefaultMaxSharedCooldown is the conservative fallback pause for malformed throttle metadata.
	DefaultMaxSharedCooldown = time.Minute

	// MaxAllowedConcurrentAttempts bounds the configurable local attempt capacity.
	MaxAllowedConcurrentAttempts = 1000
	// MaxAllowedQueuedAttempts bounds the configurable local waiter capacity.
	MaxAllowedQueuedAttempts = 10000
	// MaxAllowedSharedCooldown bounds configured shared-cooldown policy values, not arbitrary upstream Retry-After durations.
	MaxAllowedSharedCooldown = 5 * time.Minute
)

// RateLimitConfig defines the local SDK admission policy.
//
// These limits apply to consumers sharing the same
// admission controller. They do not independently
// enforce an IP-wide or distributed rate limit.
type RateLimitConfig struct {
	// WeightPerMinute sets sustained refill units per minute for this shared local scope.
	WeightPerMinute int
	// BurstWeight sets immediate token capacity; burst plus sustained allowance may not exceed the protocol allowance.
	BurstWeight int

	// MaxConcurrentAttempts bounds admitted physical HTTP attempts, including retries.
	MaxConcurrentAttempts int
	// MaxQueuedAttempts bounds admission waiters; zero disables waiting capacity.
	MaxQueuedAttempts int

	// MinSharedCooldown sets the minimum shared throttle pause.
	MinSharedCooldown time.Duration
	// MaxSharedCooldown sets the fallback pause for malformed throttle delay metadata.
	MaxSharedCooldown time.Duration
}

// DefaultRateLimitConfig returns a conservative local
// policy with headroom below the documented REST limit.
func DefaultRateLimitConfig() RateLimitConfig {
	return RateLimitConfig{
		WeightPerMinute: DefaultWeightPerMinute,
		BurstWeight:     DefaultBurstWeight,

		MaxConcurrentAttempts: DefaultMaxConcurrentAttempts,
		MaxQueuedAttempts:     DefaultMaxQueuedAttempts,

		MinSharedCooldown: DefaultMinSharedCooldown,
		MaxSharedCooldown: DefaultMaxSharedCooldown,
	}
}

// RefillRate returns the sustained token refill rate
// in weight units per second.
//
// Callers must validate the configuration before use.
func (c RateLimitConfig) RefillRate() float64 {
	return float64(c.WeightPerMinute) / 60
}

func invalidRateLimitConfig(
	field string,
	reason string,
) error {
	return &RateLimitConfigError{
		Field:  field,
		Reason: reason,
	}
}

// Validate checks the internal consistency of the
// admission policy.
//
// The burst plus sustained allowance must not exceed
// the documented protocol allowance over 60 seconds
// under the ideal token bucket model.
func (c RateLimitConfig) Validate() error {
	if c.WeightPerMinute <= 0 ||
		c.WeightPerMinute >= ProtocolRESTWeightPerMinute {
		return invalidRateLimitConfig(
			"WeightPerMinute",
			"must be positive and below the protocol allowance",
		)
	}

	if c.BurstWeight <= 0 {
		return invalidRateLimitConfig(
			"BurstWeight",
			"must be positive",
		)
	}

	// Subtraction avoids integer overflow from adding
	// an untrusted burst value to the sustained rate.
	if c.BurstWeight >
		ProtocolRESTWeightPerMinute-c.WeightPerMinute {
		return invalidRateLimitConfig(
			"BurstWeight",
			"burst and sustained allowance exceed protocol limit",
		)
	}

	if c.MaxConcurrentAttempts <= 0 ||
		c.MaxConcurrentAttempts > MaxAllowedConcurrentAttempts {
		return invalidRateLimitConfig(
			"MaxConcurrentAttempts",
			"outside permitted bounds",
		)
	}

	if c.MaxQueuedAttempts < 0 ||
		c.MaxQueuedAttempts > MaxAllowedQueuedAttempts {
		return invalidRateLimitConfig(
			"MaxQueuedAttempts",
			"outside permitted bounds",
		)
	}

	if c.MinSharedCooldown <= 0 {
		return invalidRateLimitConfig(
			"MinSharedCooldown",
			"must be positive",
		)
	}

	if c.MaxSharedCooldown < c.MinSharedCooldown {
		return invalidRateLimitConfig(
			"MaxSharedCooldown",
			"must not be below minimum cooldown",
		)
	}

	if c.MaxSharedCooldown > MaxAllowedSharedCooldown {
		return invalidRateLimitConfig(
			"MaxSharedCooldown",
			"exceeds permitted cooldown limit",
		)
	}

	return nil
}

// ValidateWeight checks whether an individual request
// can be admitted under this configuration.
func (c RateLimitConfig) ValidateWeight(weight int) error {
	if err := c.Validate(); err != nil {
		return err
	}

	if weight <= 0 {
		return ErrInvalidRequestWeight
	}

	if weight > c.BurstWeight {
		return ErrRequestWeightExceedsBurst
	}

	return nil
}
