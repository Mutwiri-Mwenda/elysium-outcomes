package hip4

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestDefaultRateLimitConfig(t *testing.T) {
	cfg := DefaultRateLimitConfig()

	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	if cfg.WeightPerMinute != 960 {
		t.Fatal("incorrect sustained allowance")
	}

	if cfg.BurstWeight != 40 {
		t.Fatal("incorrect burst capacity")
	}

	if cfg.RefillRate() != 16 {
		t.Fatal("incorrect refill rate")
	}

	if cfg.MaxConcurrentAttempts != 20 {
		t.Fatal("incorrect concurrency limit")
	}

	if cfg.MaxQueuedAttempts != 100 {
		t.Fatal("incorrect queue limit")
	}

	if cfg.MinSharedCooldown != time.Second {
		t.Fatal("incorrect minimum cooldown")
	}

	if cfg.MaxSharedCooldown != time.Minute {
		t.Fatal("incorrect maximum cooldown")
	}

	if cfg.WeightPerMinute+cfg.BurstWeight != 1000 {
		t.Fatal("incorrect 60-second weight bound")
	}
}

func TestRateLimitConfigValidation(t *testing.T) {
	tests := []struct {
		name   string
		field  string
		change func(*RateLimitConfig)
	}{
		{
			name:  "zero sustained allowance",
			field: "WeightPerMinute",
			change: func(c *RateLimitConfig) {
				c.WeightPerMinute = 0
			},
		},
		{
			name:  "negative sustained allowance",
			field: "WeightPerMinute",
			change: func(c *RateLimitConfig) {
				c.WeightPerMinute = -1
			},
		},
		{
			name:  "protocol allowance",
			field: "WeightPerMinute",
			change: func(c *RateLimitConfig) {
				c.WeightPerMinute = 1200
			},
		},
		{
			name:  "integer maximum allowance",
			field: "WeightPerMinute",
			change: func(c *RateLimitConfig) {
				c.WeightPerMinute = math.MaxInt
			},
		},
		{
			name:  "zero burst",
			field: "BurstWeight",
			change: func(c *RateLimitConfig) {
				c.BurstWeight = 0
			},
		},
		{
			name:  "negative burst",
			field: "BurstWeight",
			change: func(c *RateLimitConfig) {
				c.BurstWeight = -1
			},
		},
		{
			name:  "burst exceeds allowance",
			field: "BurstWeight",
			change: func(c *RateLimitConfig) {
				c.BurstWeight = 241
			},
		},
		{
			name:  "integer maximum burst",
			field: "BurstWeight",
			change: func(c *RateLimitConfig) {
				c.BurstWeight = math.MaxInt
			},
		},
		{
			name:  "zero concurrency",
			field: "MaxConcurrentAttempts",
			change: func(c *RateLimitConfig) {
				c.MaxConcurrentAttempts = 0
			},
		},
		{
			name:  "negative concurrency",
			field: "MaxConcurrentAttempts",
			change: func(c *RateLimitConfig) {
				c.MaxConcurrentAttempts = -1
			},
		},
		{
			name:  "excessive concurrency",
			field: "MaxConcurrentAttempts",
			change: func(c *RateLimitConfig) {
				c.MaxConcurrentAttempts =
					MaxAllowedConcurrentAttempts + 1
			},
		},
		{
			name:  "negative queue",
			field: "MaxQueuedAttempts",
			change: func(c *RateLimitConfig) {
				c.MaxQueuedAttempts = -1
			},
		},
		{
			name:  "excessive queue",
			field: "MaxQueuedAttempts",
			change: func(c *RateLimitConfig) {
				c.MaxQueuedAttempts =
					MaxAllowedQueuedAttempts + 1
			},
		},
		{
			name:  "zero minimum cooldown",
			field: "MinSharedCooldown",
			change: func(c *RateLimitConfig) {
				c.MinSharedCooldown = 0
			},
		},
		{
			name:  "negative minimum cooldown",
			field: "MinSharedCooldown",
			change: func(c *RateLimitConfig) {
				c.MinSharedCooldown = -time.Second
			},
		},
		{
			name:  "maximum below minimum cooldown",
			field: "MaxSharedCooldown",
			change: func(c *RateLimitConfig) {
				c.MaxSharedCooldown = time.Millisecond
			},
		},
		{
			name:  "excessive maximum cooldown",
			field: "MaxSharedCooldown",
			change: func(c *RateLimitConfig) {
				c.MaxSharedCooldown =
					MaxAllowedSharedCooldown + time.Nanosecond
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultRateLimitConfig()

			tt.change(&cfg)

			err := cfg.Validate()

			if !errors.Is(err, ErrInvalidRateLimitConfig) {
				t.Fatalf(
					"expected invalid configuration, got %v",
					err,
				)
			}

			var typed *RateLimitConfigError

			if !errors.As(err, &typed) {
				t.Fatal("expected typed configuration error")
			}

			if typed.Field != tt.field {
				t.Fatalf(
					"field=%q, want %q",
					typed.Field,
					tt.field,
				)
			}
		})
	}
}

func TestRateLimitConfigValidBoundaries(t *testing.T) {
	tests := []struct {
		name   string
		change func(*RateLimitConfig)
	}{
		{
			name: "exact protocol envelope",
			change: func(c *RateLimitConfig) {
				c.BurstWeight = 240
			},
		},
		{
			name: "minimum allowance",
			change: func(c *RateLimitConfig) {
				c.WeightPerMinute = 1
			},
		},
		{
			name: "minimum burst",
			change: func(c *RateLimitConfig) {
				c.BurstWeight = 1
			},
		},
		{
			name: "maximum concurrency",
			change: func(c *RateLimitConfig) {
				c.MaxConcurrentAttempts =
					MaxAllowedConcurrentAttempts
			},
		},
		{
			name: "zero queue",
			change: func(c *RateLimitConfig) {
				c.MaxQueuedAttempts = 0
			},
		},
		{
			name: "maximum queue",
			change: func(c *RateLimitConfig) {
				c.MaxQueuedAttempts =
					MaxAllowedQueuedAttempts
			},
		},
		{
			name: "equal cooldowns",
			change: func(c *RateLimitConfig) {
				c.MaxSharedCooldown = c.MinSharedCooldown
			},
		},
		{
			name: "maximum cooldown",
			change: func(c *RateLimitConfig) {
				c.MaxSharedCooldown =
					MaxAllowedSharedCooldown
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultRateLimitConfig()

			tt.change(&cfg)

			if err := cfg.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRateLimitConfigZeroValue(t *testing.T) {
	var cfg RateLimitConfig

	if !errors.Is(
		cfg.Validate(),
		ErrInvalidRateLimitConfig,
	) {
		t.Fatal("zero configuration must be rejected")
	}
}

func TestRateLimitConfigRefillRate(t *testing.T) {
	tests := []struct {
		weight int
		want   float64
	}{
		{weight: 60, want: 1},
		{weight: 600, want: 10},
		{weight: 960, want: 16},
		{weight: 30, want: 0.5},
		{weight: 1, want: 1.0 / 60},
	}

	for _, tt := range tests {
		cfg := DefaultRateLimitConfig()

		cfg.WeightPerMinute = tt.weight

		if cfg.RefillRate() != tt.want {
			t.Fatalf(
				"rate=%v, want %v",
				cfg.RefillRate(),
				tt.want,
			)
		}
	}
}

func TestRateLimitConfigValidateWeight(t *testing.T) {
	cfg := DefaultRateLimitConfig()

	tests := []struct {
		name   string
		weight int
		want   error
	}{
		{"negative", -1, ErrInvalidRequestWeight},
		{"zero", 0, ErrInvalidRequestWeight},
		{"minimum", 1, nil},
		{"order book", 2, nil},
		{"metadata", 20, nil},
		{"exact burst", 40, nil},
		{"above burst", 41, ErrRequestWeightExceedsBurst},
		{"maximum integer", math.MaxInt, ErrRequestWeightExceedsBurst},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := cfg.ValidateWeight(tt.weight)

			if !errors.Is(err, tt.want) {
				t.Fatalf(
					"error=%v, want %v",
					err,
					tt.want,
				)
			}
		})
	}
}

func TestRateLimitConfigValidateWeightInvalidConfig(t *testing.T) {
	var cfg RateLimitConfig

	err := cfg.ValidateWeight(20)

	if !errors.Is(err, ErrInvalidRateLimitConfig) {
		t.Fatal("invalid configuration was accepted")
	}
}

func TestRateLimitConfigBudgetInvariant(t *testing.T) {
	var accepted int
	var rejected int

	for sustained := 1; sustained <= 1200; sustained++ {
		for burst := 1; burst <= 1200; burst++ {
			cfg := DefaultRateLimitConfig()

			cfg.WeightPerMinute = sustained
			cfg.BurstWeight = burst

			err := cfg.Validate()

			expectedValid :=
				sustained+burst <= ProtocolRESTWeightPerMinute

			if expectedValid && err != nil {
				t.Fatalf(
					"valid configuration rejected: sustained=%d burst=%d",
					sustained,
					burst,
				)
			}

			if !expectedValid && err == nil {
				t.Fatalf(
					"invalid configuration accepted: sustained=%d burst=%d",
					sustained,
					burst,
				)
			}

			if err == nil {
				accepted++
			} else {
				rejected++
			}
		}
	}

	t.Logf(
		"validated %d combinations: accepted=%d rejected=%d",
		accepted+rejected,
		accepted,
		rejected,
	)
}

func FuzzRateLimitConfig(f *testing.F) {
	f.Add(960, 40)
	f.Add(1200, 1)
	f.Add(1, 1199)
	f.Add(0, 0)
	f.Add(-1, -1)
	f.Add(math.MaxInt, math.MaxInt)
	f.Add(math.MinInt, math.MinInt)

	f.Fuzz(func(t *testing.T, sustained int, burst int) {
		cfg := DefaultRateLimitConfig()

		cfg.WeightPerMinute = sustained
		cfg.BurstWeight = burst

		err := cfg.Validate()

		expectedValid :=
			sustained > 0 &&
				sustained < ProtocolRESTWeightPerMinute &&
				burst > 0 &&
				burst <= ProtocolRESTWeightPerMinute-sustained

		if expectedValid != (err == nil) {
			t.Fatalf(
				"validation mismatch: sustained=%d burst=%d error=%v",
				sustained,
				burst,
				err,
			)
		}

		if err == nil {
			rate := cfg.RefillRate()

			if math.IsNaN(rate) ||
				math.IsInf(rate, 0) ||
				rate <= 0 {
				t.Fatal("invalid refill rate")
			}
		}
	})
}
