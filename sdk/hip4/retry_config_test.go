package hip4

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestClientDefaultRetryConfiguration(t *testing.T) {
	client, err := NewClient(Config{
		Network: Mainnet,
	})

	if err != nil {
		t.Fatal(err)
	}

	if client.RetryPolicy() != DefaultRetryPolicy() {
		t.Fatal("unexpected default retry policy")
	}

	if client.RetryBudget() != DefaultRetryBudget() {
		t.Fatal("unexpected default retry budget")
	}
}

func TestClientCustomRetryConfiguration(t *testing.T) {
	policy := RetryPolicy{
		MaxAttempts:       5,
		InitialBackoff:    100 * time.Millisecond,
		MaxBackoff:        3 * time.Second,
		BackoffMultiplier: 2,
		JitterFraction:    0.1,
	}

	budget := RetryBudget{
		OperationTimeout: 30 * time.Second,
		MinAttemptBudget: 500 * time.Millisecond,
	}

	client, err := NewClient(Config{
		Network:     Testnet,
		RetryPolicy: &policy,
		RetryBudget: &budget,
	})

	if err != nil {
		t.Fatal(err)
	}

	if client.RetryPolicy() != policy {
		t.Fatal("custom retry policy was not retained")
	}

	if client.RetryBudget() != budget {
		t.Fatal("custom retry budget was not retained")
	}
}

func TestClientInvalidRetryConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		policy *RetryPolicy
		budget *RetryBudget
		want   string
	}{
		{
			name:   "zero retry policy",
			policy: &RetryPolicy{},
			want:   "invalid retry policy",
		},
		{
			name:   "zero retry budget",
			budget: &RetryBudget{},
			want:   "invalid retry budget",
		},
		{
			name: "negative attempts",
			policy: &RetryPolicy{
				MaxAttempts: -1,
			},
			want: "invalid retry policy",
		},
		{
			name: "invalid operation timeout",
			budget: &RetryBudget{
				OperationTimeout: -time.Second,
				MinAttemptBudget: time.Millisecond,
			},
			want: "invalid retry budget",
		},
		{
			name: "attempt reserve exceeds timeout",
			budget: &RetryBudget{
				OperationTimeout: time.Second,
				MinAttemptBudget: 2 * time.Second,
			},
			want: "invalid retry budget",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewClient(Config{
				Network:     Mainnet,
				RetryPolicy: tt.policy,
				RetryBudget: tt.budget,
			})

			if err == nil {
				t.Fatal("invalid configuration accepted")
			}

			if client != nil {
				t.Fatal("invalid configuration returned a client")
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestClientRetryConfigurationIsolation(t *testing.T) {
	policy := DefaultRetryPolicy()
	budget := DefaultRetryBudget()

	client, err := NewClient(Config{
		Network:     Mainnet,
		RetryPolicy: &policy,
		RetryBudget: &budget,
	})

	if err != nil {
		t.Fatal(err)
	}

	policy.MaxAttempts = 10
	budget.OperationTimeout = time.Minute

	if client.RetryPolicy() != DefaultRetryPolicy() {
		t.Fatal("caller mutation changed client policy")
	}

	if client.RetryBudget() != DefaultRetryBudget() {
		t.Fatal("caller mutation changed client budget")
	}
}

func TestClientRetryConfigurationGetterIsolation(t *testing.T) {
	client, err := NewClient(Config{
		Network: Mainnet,
	})

	if err != nil {
		t.Fatal(err)
	}

	policy := client.RetryPolicy()
	budget := client.RetryBudget()

	policy.MaxAttempts = 10
	budget.OperationTimeout = time.Minute

	if policy.MaxAttempts != 10 {
		t.Fatal("unexpected local policy")
	}

	if budget.OperationTimeout != time.Minute {
		t.Fatal("unexpected local budget")
	}

	if client.RetryPolicy() != DefaultRetryPolicy() {
		t.Fatal("getter exposed mutable client policy")
	}

	if client.RetryBudget() != DefaultRetryBudget() {
		t.Fatal("getter exposed mutable client budget")
	}
}

func TestClientRetriesDisabledConfiguration(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 1

	client, err := NewClient(Config{
		Network:     Mainnet,
		RetryPolicy: &policy,
	})

	if err != nil {
		t.Fatal(err)
	}

	if client.RetryPolicy().MaxAttempts != 1 {
		t.Fatal("disabled retry configuration was not retained")
	}
}

func TestClientPartialRetryConfiguration(t *testing.T) {
	t.Run("custom policy default budget", func(t *testing.T) {
		policy := DefaultRetryPolicy()
		policy.MaxAttempts = 5

		client, err := NewClient(Config{
			Network:     Mainnet,
			RetryPolicy: &policy,
		})

		if err != nil {
			t.Fatal(err)
		}

		if client.RetryPolicy() != policy {
			t.Fatal("custom policy was lost")
		}

		if client.RetryBudget() != DefaultRetryBudget() {
			t.Fatal("default budget was not applied")
		}
	})

	t.Run("default policy custom budget", func(t *testing.T) {
		budget := DefaultRetryBudget()
		budget.OperationTimeout = time.Minute

		client, err := NewClient(Config{
			Network:     Mainnet,
			RetryBudget: &budget,
		})

		if err != nil {
			t.Fatal(err)
		}

		if client.RetryPolicy() != DefaultRetryPolicy() {
			t.Fatal("default policy was not applied")
		}

		if client.RetryBudget() != budget {
			t.Fatal("custom budget was lost")
		}
	})
}

func TestClientConcurrentRetryConfigurationAccess(t *testing.T) {
	client, err := NewClient(Config{
		Network: Mainnet,
	})

	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < 100; j++ {
				policy := client.RetryPolicy()
				budget := client.RetryBudget()

				if policy != DefaultRetryPolicy() {
					t.Error("unexpected concurrent policy")
					return
				}

				if budget != DefaultRetryBudget() {
					t.Error("unexpected concurrent budget")
					return
				}

				policy.MaxAttempts = 1
				budget.OperationTimeout = time.Second
			}
		}()
	}

	wg.Wait()

	if client.RetryPolicy() != DefaultRetryPolicy() {
		t.Fatal("client policy changed")
	}

	if client.RetryBudget() != DefaultRetryBudget() {
		t.Fatal("client budget changed")
	}
}
