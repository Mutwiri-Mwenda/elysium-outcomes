package hip4

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
)

func newOwnershipTestClient(
	t *testing.T,
	config Config,
) *Client {
	t.Helper()

	client, err := NewClient(config)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(client.CloseIdleConnections)

	return client
}

func newOwnershipTestLimiter(
	t *testing.T,
	config RateLimitConfig,
) *RateLimiter {
	t.Helper()

	limiter, err := NewRateLimiter(config)

	if err != nil {
		t.Fatal(err)
	}

	return limiter
}

func TestRateLimiterConstruction(t *testing.T) {
	config := DefaultRateLimitConfig()

	limiter := newOwnershipTestLimiter(
		t,
		config,
	)

	if limiter.Config() != config {
		t.Fatal("configuration mismatch")
	}

	snapshot := requireAdmissionSnapshot(
		t,
		limiter.controller,
	)

	if snapshot.Tokens !=
		float64(config.BurstWeight) {
		t.Fatal("incorrect initial token balance")
	}

	if snapshot.InFlight != 0 ||
		snapshot.Queued != 0 {
		t.Fatal("limiter is not initially empty")
	}
}

func TestRateLimiterInvalidConfiguration(
	t *testing.T,
) {
	config := DefaultRateLimitConfig()
	config.BurstWeight = 0

	limiter, err := NewRateLimiter(config)

	if limiter != nil {
		t.Fatal("invalid configuration returned limiter")
	}

	if !errors.Is(
		err,
		ErrInvalidRateLimitConfig,
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRateLimiterConfigurationIsolation(
	t *testing.T,
) {
	config := DefaultRateLimitConfig()

	limiter := newOwnershipTestLimiter(
		t,
		config,
	)

	original := config

	config.BurstWeight = 1

	if limiter.Config() != original {
		t.Fatal("external configuration modified limiter")
	}

	copy := limiter.Config()
	copy.MaxConcurrentAttempts = 1

	if limiter.Config() != original {
		t.Fatal("configuration accessor exposed mutable state")
	}
}

func TestRateLimiterUninitialized(t *testing.T) {
	var nilLimiter *RateLimiter

	tests := []*RateLimiter{
		nilLimiter,
		{},
	}

	for _, limiter := range tests {
		if !errors.Is(
			limiter.validate(),
			ErrAdmissionUnavailable,
		) {
			t.Fatal("invalid limiter accepted")
		}

		if limiter.Config() != (RateLimitConfig{}) {
			t.Fatal("invalid limiter returned configuration")
		}
	}
}

func TestRateLimiterDefaultSharedOwnership(
	t *testing.T,
) {
	first := newOwnershipTestClient(
		t,
		Config{
			Network: Mainnet,
		},
	)

	second := newOwnershipTestClient(
		t,
		Config{
			Network: Mainnet,
		},
	)

	if first.RateLimiter() == nil {
		t.Fatal("missing default limiter")
	}

	if first.RateLimiter() !=
		second.RateLimiter() {
		t.Fatal("default clients have independent limiters")
	}
}

func TestRateLimiterDefaultCrossNetworkOwnership(
	t *testing.T,
) {
	mainnet := newOwnershipTestClient(
		t,
		Config{
			Network: Mainnet,
		},
	)

	testnet := newOwnershipTestClient(
		t,
		Config{
			Network: Testnet,
		},
	)

	if mainnet.RateLimiter() !=
		testnet.RateLimiter() {
		t.Fatal("default scope differs across networks")
	}
}

func TestRateLimiterDefaultCrossURLScope(
	t *testing.T,
) {
	first := newOwnershipTestClient(
		t,
		Config{
			Network: Mainnet,
			BaseURL: "http://127.0.0.1:8081",
		},
	)

	second := newOwnershipTestClient(
		t,
		Config{
			Network: Mainnet,
			BaseURL: "http://127.0.0.1:8082",
		},
	)

	if first.RateLimiter() !=
		second.RateLimiter() {
		t.Fatal("default scope incorrectly depends on URL")
	}
}

func TestRateLimiterExplicitSharedOwnership(
	t *testing.T,
) {
	limiter := newOwnershipTestLimiter(
		t,
		DefaultRateLimitConfig(),
	)

	first := newOwnershipTestClient(
		t,
		Config{
			Network:     Mainnet,
			RateLimiter: limiter,
		},
	)

	second := newOwnershipTestClient(
		t,
		Config{
			Network:     Testnet,
			RateLimiter: limiter,
		},
	)

	if first.RateLimiter() != limiter ||
		second.RateLimiter() != limiter {
		t.Fatal("explicit limiter was not preserved")
	}
}

func TestRateLimiterExplicitScopeIsolation(
	t *testing.T,
) {
	firstLimiter := newOwnershipTestLimiter(
		t,
		DefaultRateLimitConfig(),
	)

	secondLimiter := newOwnershipTestLimiter(
		t,
		DefaultRateLimitConfig(),
	)

	first := newOwnershipTestClient(
		t,
		Config{
			Network:     Mainnet,
			RateLimiter: firstLimiter,
		},
	)

	second := newOwnershipTestClient(
		t,
		Config{
			Network:     Mainnet,
			RateLimiter: secondLimiter,
		},
	)

	if first.RateLimiter() ==
		second.RateLimiter() {
		t.Fatal("independent scopes were merged")
	}

	defaultClient := newOwnershipTestClient(
		t,
		Config{
			Network: Mainnet,
		},
	)

	if defaultClient.RateLimiter() == firstLimiter ||
		defaultClient.RateLimiter() == secondLimiter {
		t.Fatal("explicit scope replaced default scope")
	}
}

func TestRateLimiterInvalidClientInjection(
	t *testing.T,
) {
	client, err := NewClient(
		Config{
			Network:     Mainnet,
			RateLimiter: &RateLimiter{},
		},
	)

	if client != nil {
		t.Fatal("invalid limiter returned client")
	}

	if !errors.Is(err, ErrAdmissionUnavailable) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRateLimiterNilClientAccessor(t *testing.T) {
	var client *Client

	if client.RateLimiter() != nil {
		t.Fatal("nil client returned limiter")
	}
}

func TestRateLimiterSharedTokenAccounting(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		limiter := newOwnershipTestLimiter(
			t,
			DefaultRateLimitConfig(),
		)

		first := newOwnershipTestClient(
			t,
			Config{
				Network:     Mainnet,
				RateLimiter: limiter,
			},
		)

		second := newOwnershipTestClient(
			t,
			Config{
				Network:     Mainnet,
				RateLimiter: limiter,
			},
		)

		releaseFirst := acquireTestAdmission(
			t,
			first.RateLimiter().controller,
			20,
		)

		defer releaseFirst()

		requireInvariantTokens(
			t,
			second.RateLimiter().controller,
			20,
		)

		releaseSecond := acquireTestAdmission(
			t,
			second.RateLimiter().controller,
			20,
		)

		defer releaseSecond()

		requireInvariantTokens(
			t,
			first.RateLimiter().controller,
			0,
		)

		snapshot := requireAdmissionSnapshot(
			t,
			limiter.controller,
		)

		if snapshot.InFlight != 2 {
			t.Fatal("concurrency state is not shared")
		}

		releaseFirst()
		releaseSecond()

		requireLifecycleClean(
			t,
			limiter.controller,
		)
	})
}

func TestRateLimiterIndependentTokenAccounting(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		first := newOwnershipTestLimiter(
			t,
			DefaultRateLimitConfig(),
		)

		second := newOwnershipTestLimiter(
			t,
			DefaultRateLimitConfig(),
		)

		release := acquireTestAdmission(
			t,
			first.controller,
			40,
		)

		release()

		requireInvariantTokens(
			t,
			first.controller,
			0,
		)

		requireInvariantTokens(
			t,
			second.controller,
			40,
		)

		requireLifecycleClean(t, first.controller)
		requireLifecycleClean(t, second.controller)
	})
}

func TestRateLimiterSharedCooldownOwnership(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		limiter := newOwnershipTestLimiter(
			t,
			DefaultRateLimitConfig(),
		)

		first := newOwnershipTestClient(
			t,
			Config{
				Network:     Mainnet,
				RateLimiter: limiter,
			},
		)

		second := newOwnershipTestClient(
			t,
			Config{
				Network:     Mainnet,
				RateLimiter: limiter,
			},
		)

		if err := first.RateLimiter().
			controller.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		firstSnapshot := requireAdmissionSnapshot(
			t,
			first.RateLimiter().controller,
		)

		secondSnapshot := requireAdmissionSnapshot(
			t,
			second.RateLimiter().controller,
		)

		if firstSnapshot.CooldownUntil.IsZero() {
			t.Fatal("cooldown was not activated")
		}

		if !firstSnapshot.CooldownUntil.Equal(
			secondSnapshot.CooldownUntil,
		) {
			t.Fatal("cooldown state is not shared")
		}
	})
}

func TestRateLimiterCloseIdlePreservesState(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		limiter := newOwnershipTestLimiter(
			t,
			DefaultRateLimitConfig(),
		)

		first := newOwnershipTestClient(
			t,
			Config{
				Network:     Mainnet,
				RateLimiter: limiter,
			},
		)

		second := newOwnershipTestClient(
			t,
			Config{
				Network:     Mainnet,
				RateLimiter: limiter,
			},
		)

		release := acquireTestAdmission(
			t,
			limiter.controller,
			20,
		)

		defer release()

		if err := limiter.controller.Observe(
			cooldown429("5"),
		); err != nil {
			t.Fatal(err)
		}

		before := requireAdmissionSnapshot(
			t,
			limiter.controller,
		)

		first.CloseIdleConnections()
		first.CloseIdleConnections()

		after := requireAdmissionSnapshot(
			t,
			second.RateLimiter().controller,
		)

		if before != after {
			t.Fatalf(
				"closing connections modified limiter: "+
					"before=%+v after=%+v",
				before,
				after,
			)
		}

		release()

		requireLifecycleClean(
			t,
			limiter.controller,
		)
	})
}

func TestRateLimiterConcurrentDefaultOwnership(
	t *testing.T,
) {
	const workers = 1000

	expected, err := getDefaultRateLimiter()

	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})

	var wg sync.WaitGroup

	for i := range workers {
		network := Mainnet

		if i%2 == 0 {
			network = Testnet
		}

		wg.Add(1)

		go func(network Network) {
			defer wg.Done()

			<-start

			client, err := NewClient(
				Config{
					Network: network,
				},
			)

			if err != nil {
				t.Error(err)
				return
			}

			defer client.CloseIdleConnections()

			if client.RateLimiter() != expected {
				t.Error(
					"concurrent client received different limiter",
				)
			}
		}(network)
	}

	close(start)

	wg.Wait()
}

func TestRateLimiterSharedConcurrencyLimit(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		config := DefaultRateLimitConfig()

		config.MaxConcurrentAttempts = 1
		config.MaxQueuedAttempts = 0

		limiter := newOwnershipTestLimiter(
			t,
			config,
		)

		first := newOwnershipTestClient(
			t,
			Config{
				Network:     Mainnet,
				RateLimiter: limiter,
			},
		)

		second := newOwnershipTestClient(
			t,
			Config{
				Network:     Mainnet,
				RateLimiter: limiter,
			},
		)

		release := acquireTestAdmission(
			t,
			first.RateLimiter().controller,
			2,
		)

		defer release()

		rejected, err := second.RateLimiter().
			controller.Acquire(
			context.Background(),
			2,
		)

		if rejected != nil {
			rejected()
			t.Fatal("shared concurrency limit exceeded")
		}

		if !errors.Is(
			err,
			ErrAdmissionQueueFull,
		) {
			t.Fatalf("unexpected error: %v", err)
		}

		requireInvariantTokens(
			t,
			limiter.controller,
			38,
		)

		release()

		next := acquireTestAdmission(
			t,
			second.RateLimiter().controller,
			2,
		)

		next()

		requireInvariantTokens(
			t,
			limiter.controller,
			36,
		)

		requireLifecycleClean(
			t,
			limiter.controller,
		)
	})
}
