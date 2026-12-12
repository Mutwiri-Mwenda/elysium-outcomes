package hip4

import "time"

const (
	ProtocolRESTWeightPerMinute = 1200

	DefaultWeightPerMinute = 960
	DefaultBurstWeight     = 40

	DefaultMaxConcurrentAttempts = 20
	DefaultMaxQueuedAttempts     = 100

	DefaultMinSharedCooldown = time.Second
	DefaultMaxSharedCooldown = time.Minute

	MaxAllowedConcurrentAttempts = 1000
	MaxAllowedQueuedAttempts     = 10000
	MaxAllowedSharedCooldown     = 5 * time.Minute
)

// RateLimitConfig defines the local SDK admission policy.
//
// These limits apply to consumers sharing the same
// admission controller. They do not independently
// enforce an IP-wide or distributed rate limit.
type RateLimitConfig struct {
	WeightPerMinute int
	BurstWeight     int

	MaxConcurrentAttempts int
	MaxQueuedAttempts     int

	MinSharedCooldown time.Duration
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
