package hip4

import (
	"math"
	"testing"
	"time"
)

func TestDefaultRetryPolicy(t *testing.T) {
	policy := DefaultRetryPolicy()

	if policy.MaxAttempts != 3 {
		t.Fatal("incorrect default maximum attempts")
	}

	if policy.InitialBackoff != 200*time.Millisecond {
		t.Fatal("incorrect default initial backoff")
	}

	if policy.MaxBackoff != 5*time.Second {
		t.Fatal("incorrect default maximum backoff")
	}

	if policy.BackoffMultiplier != 2.0 {
		t.Fatal("incorrect default multiplier")
	}

	if policy.JitterFraction != 0.2 {
		t.Fatal("incorrect default jitter fraction")
	}

	if err := policy.Validate(); err != nil {
		t.Fatalf("default policy is invalid: %v", err)
	}
}

func TestRetryPolicyValidation(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(*RetryPolicy)
		wantErr bool
	}{
		{
			name: "valid default policy",
		},
		{
			name: "retries disabled",
			modify: func(p *RetryPolicy) {
				p.MaxAttempts = 1
			},
		},
		{
			name: "zero attempts",
			modify: func(p *RetryPolicy) {
				p.MaxAttempts = 0
			},
			wantErr: true,
		},
		{
			name: "negative attempts",
			modify: func(p *RetryPolicy) {
				p.MaxAttempts = -1
			},
			wantErr: true,
		},
		{
			name: "maximum allowed attempts",
			modify: func(p *RetryPolicy) {
				p.MaxAttempts = MaxAllowedAttempts
			},
		},
		{
			name: "excessive attempts",
			modify: func(p *RetryPolicy) {
				p.MaxAttempts = MaxAllowedAttempts + 1
			},
			wantErr: true,
		},
		{
			name: "zero initial backoff",
			modify: func(p *RetryPolicy) {
				p.InitialBackoff = 0
			},
			wantErr: true,
		},
		{
			name: "negative initial backoff",
			modify: func(p *RetryPolicy) {
				p.InitialBackoff = -time.Second
			},
			wantErr: true,
		},
		{
			name: "zero maximum backoff",
			modify: func(p *RetryPolicy) {
				p.MaxBackoff = 0
			},
			wantErr: true,
		},
		{
			name: "negative maximum backoff",
			modify: func(p *RetryPolicy) {
				p.MaxBackoff = -time.Second
			},
			wantErr: true,
		},
		{
			name: "initial exceeds maximum",
			modify: func(p *RetryPolicy) {
				p.InitialBackoff = 10 * time.Second
				p.MaxBackoff = time.Second
			},
			wantErr: true,
		},
		{
			name: "equal initial and maximum",
			modify: func(p *RetryPolicy) {
				p.InitialBackoff = time.Second
				p.MaxBackoff = time.Second
			},
		},
		{
			name: "maximum allowed backoff",
			modify: func(p *RetryPolicy) {
				p.MaxBackoff = MaxAllowedBackoff
			},
		},
		{
			name: "excessive maximum backoff",
			modify: func(p *RetryPolicy) {
				p.MaxBackoff = MaxAllowedBackoff +
					time.Second
			},
			wantErr: true,
		},
		{
			name: "constant backoff multiplier",
			modify: func(p *RetryPolicy) {
				p.BackoffMultiplier = 1
			},
		},
		{
			name: "maximum multiplier",
			modify: func(p *RetryPolicy) {
				p.BackoffMultiplier = 10
			},
		},
		{
			name: "multiplier below minimum",
			modify: func(p *RetryPolicy) {
				p.BackoffMultiplier = 0.5
			},
			wantErr: true,
		},
		{
			name: "excessive multiplier",
			modify: func(p *RetryPolicy) {
				p.BackoffMultiplier = 11
			},
			wantErr: true,
		},
		{
			name: "NaN multiplier",
			modify: func(p *RetryPolicy) {
				p.BackoffMultiplier = math.NaN()
			},
			wantErr: true,
		},
		{
			name: "positive infinite multiplier",
			modify: func(p *RetryPolicy) {
				p.BackoffMultiplier = math.Inf(1)
			},
			wantErr: true,
		},
		{
			name: "negative infinite multiplier",
			modify: func(p *RetryPolicy) {
				p.BackoffMultiplier = math.Inf(-1)
			},
			wantErr: true,
		},
		{
			name: "jitter disabled",
			modify: func(p *RetryPolicy) {
				p.JitterFraction = 0
			},
		},
		{
			name: "maximum jitter",
			modify: func(p *RetryPolicy) {
				p.JitterFraction = 1
			},
		},
		{
			name: "negative jitter",
			modify: func(p *RetryPolicy) {
				p.JitterFraction = -0.1
			},
			wantErr: true,
		},
		{
			name: "excessive jitter",
			modify: func(p *RetryPolicy) {
				p.JitterFraction = 1.1
			},
			wantErr: true,
		},
		{
			name: "NaN jitter",
			modify: func(p *RetryPolicy) {
				p.JitterFraction = math.NaN()
			},
			wantErr: true,
		},
		{
			name: "positive infinite jitter",
			modify: func(p *RetryPolicy) {
				p.JitterFraction = math.Inf(1)
			},
			wantErr: true,
		},
		{
			name: "negative infinite jitter",
			modify: func(p *RetryPolicy) {
				p.JitterFraction = math.Inf(-1)
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy := DefaultRetryPolicy()

			if tt.modify != nil {
				tt.modify(&policy)
			}

			err := policy.Validate()

			if (err != nil) != tt.wantErr {
				t.Fatalf(
					"Validate() error = %v, wantErr = %v",
					err,
					tt.wantErr,
				)
			}
		})
	}
}

func TestRetryPolicyZeroValue(t *testing.T) {
	var policy RetryPolicy

	if err := policy.Validate(); err == nil {
		t.Fatal("zero-value policy must be rejected")
	}
}

func TestDefaultRetryPolicyIsolation(t *testing.T) {
	first := DefaultRetryPolicy()
	second := DefaultRetryPolicy()

	first.MaxAttempts = 10
	first.InitialBackoff = time.Second

	if second.MaxAttempts != DefaultMaxAttempts {
		t.Fatal("default policies share mutable state")
	}

	if second.InitialBackoff != DefaultInitialBackoff {
		t.Fatal("default backoff was unexpectedly modified")
	}
}
