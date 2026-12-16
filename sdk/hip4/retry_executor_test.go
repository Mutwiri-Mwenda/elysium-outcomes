package hip4

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func executorTestPolicy() RetryPolicy {
	policy := DefaultRetryPolicy()
	policy.JitterFraction = 0

	return policy
}

func TestExecuteWithRetryFirstAttemptSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		start := time.Now()

		result, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			DefaultRetryBudget(),
			func(ctx context.Context) (string, error) {
				calls++
				return "success", nil
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		if result != "success" || calls != 1 {
			t.Fatalf(
				"result=%q calls=%d",
				result,
				calls,
			)
		}

		if time.Since(start) != 0 {
			t.Fatal("successful operation incurred retry delay")
		}
	})
}

func TestExecuteWithRetryTransientRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		start := time.Now()

		result, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			DefaultRetryBudget(),
			func(ctx context.Context) (int, error) {
				calls++

				if calls < 3 {
					return 0, &HTTPError{
						StatusCode: http.StatusServiceUnavailable,
					}
				}

				return 42, nil
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		if result != 42 || calls != 3 {
			t.Fatalf(
				"result=%d calls=%d",
				result,
				calls,
			)
		}

		if elapsed := time.Since(start); elapsed != 600*time.Millisecond {
			t.Fatalf("unexpected retry duration: %s", elapsed)
		}
	})
}

func TestExecuteWithRetryAttemptsExhausted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		start := time.Now()

		upstream := &HTTPError{
			StatusCode: http.StatusServiceUnavailable,
		}

		result, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			DefaultRetryBudget(),
			func(ctx context.Context) (int, error) {
				calls++
				return 99, upstream
			},
		)

		if result != 0 {
			t.Fatal("failed operation returned a partial result")
		}

		if !errors.Is(err, ErrRetryAttemptsExhausted) {
			t.Fatalf("unexpected error: %v", err)
		}

		if !errors.Is(err, upstream) {
			t.Fatal("original upstream failure was lost")
		}

		var retryErr *RetryError

		if !errors.As(err, &retryErr) {
			t.Fatal("expected RetryError")
		}

		if retryErr.Attempts != 3 || calls != 3 {
			t.Fatalf(
				"attempts=%d calls=%d",
				retryErr.Attempts,
				calls,
			)
		}

		if time.Since(start) != 600*time.Millisecond {
			t.Fatal("unexpected waiting duration")
		}
	})
}

func TestExecuteWithRetryPermanentFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		start := time.Now()

		upstream := &HTTPError{
			StatusCode: http.StatusBadRequest,
		}

		_, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			DefaultRetryBudget(),
			func(ctx context.Context) (int, error) {
				calls++
				return 0, upstream
			},
		)

		if err != upstream {
			t.Fatal("original permanent error was not returned")
		}

		if calls != 1 {
			t.Fatal("permanent failure was retried")
		}

		if time.Since(start) != 0 {
			t.Fatal("permanent failure incurred retry delay")
		}
	})
}

func TestExecuteWithRetryPermanentFailureAfterRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0

		permanent := &HTTPError{
			StatusCode: http.StatusUnauthorized,
		}

		_, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			DefaultRetryBudget(),
			func(ctx context.Context) (int, error) {
				calls++

				if calls == 1 {
					return 0, &HTTPError{
						StatusCode: http.StatusServiceUnavailable,
					}
				}

				return 0, permanent
			},
		)

		if calls != 2 {
			t.Fatalf("calls=%d, want 2", calls)
		}

		if !errors.Is(err, permanent) {
			t.Fatal("last upstream failure was lost")
		}

		if !errors.Is(err, ErrNotRetryable) {
			t.Fatal("termination reason was lost")
		}

		var retryErr *RetryError

		if !errors.As(err, &retryErr) ||
			retryErr.Attempts != 2 {
			t.Fatal("incorrect retry attempt metadata")
		}
	})
}

func TestExecuteWithRetryDisabled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		policy := executorTestPolicy()
		policy.MaxAttempts = 1

		calls := 0
		start := time.Now()

		_, err := executeWithRetry(
			context.Background(),
			policy,
			DefaultRetryBudget(),
			func(ctx context.Context) (int, error) {
				calls++

				return 0, &HTTPError{
					StatusCode: http.StatusServiceUnavailable,
				}
			},
		)

		if !errors.Is(err, ErrRetryAttemptsExhausted) {
			t.Fatalf("unexpected error: %v", err)
		}

		if calls != 1 || time.Since(start) != 0 {
			t.Fatal("disabled retries executed additional work")
		}
	})
}

func TestExecuteWithRetryServerDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		start := time.Now()

		result, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			DefaultRetryBudget(),
			func(ctx context.Context) (string, error) {
				calls++

				if calls == 1 {
					return "", &HTTPError{
						StatusCode: http.StatusTooManyRequests,
						RetryAfter: "2",
					}
				}

				return "recovered", nil
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		if result != "recovered" || calls != 2 {
			t.Fatal("unexpected recovery result")
		}

		if time.Since(start) != 2*time.Second {
			t.Fatal("server-directed waiting period was not respected")
		}
	})
}

func TestExecuteWithRetryServerDelayTooLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		start := time.Now()

		_, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			DefaultRetryBudget(),
			func(ctx context.Context) (int, error) {
				calls++

				return 0, &HTTPError{
					StatusCode: http.StatusTooManyRequests,
					RetryAfter: "30",
				}
			},
		)

		if !errors.Is(err, ErrRetryAfterTooLong) {
			t.Fatalf("unexpected error: %v", err)
		}

		if !errors.Is(err, ErrRateLimited) {
			t.Fatal("rate limit error was lost")
		}

		if calls != 1 || time.Since(start) != 0 {
			t.Fatal("excessive server delay was not rejected")
		}
	})
}

func TestExecuteWithRetryInsufficientBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		budget := RetryBudget{
			OperationTimeout: 300 * time.Millisecond,
			MinAttemptBudget: 250 * time.Millisecond,
		}

		calls := 0
		start := time.Now()

		_, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			budget,
			func(ctx context.Context) (int, error) {
				calls++

				return 0, &HTTPError{
					StatusCode: http.StatusServiceUnavailable,
				}
			},
		)

		if !errors.Is(err, ErrRetryBudgetExhausted) {
			t.Fatalf("unexpected error: %v", err)
		}

		if calls != 1 || time.Since(start) != 0 {
			t.Fatal("retry was admitted without sufficient budget")
		}
	})
}

func TestExecuteWithRetryExactBudgetBoundary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		budget := RetryBudget{
			OperationTimeout: 450 * time.Millisecond,
			MinAttemptBudget: 250 * time.Millisecond,
		}

		calls := 0

		result, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			budget,
			func(ctx context.Context) (int, error) {
				calls++

				if calls == 1 {
					return 0, &HTTPError{
						StatusCode: http.StatusServiceUnavailable,
					}
				}

				return 42, nil
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		if result != 42 || calls != 2 {
			t.Fatal("exact budget boundary was rejected")
		}
	})
}

func TestExecuteWithRetryParentDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parent, cancel := context.WithTimeout(
			context.Background(),
			300*time.Millisecond,
		)
		defer cancel()

		calls := 0

		_, err := executeWithRetry(
			parent,
			executorTestPolicy(),
			DefaultRetryBudget(),
			func(ctx context.Context) (int, error) {
				calls++

				return 0, &HTTPError{
					StatusCode: http.StatusServiceUnavailable,
				}
			},
		)

		if !errors.Is(err, ErrRetryBudgetExhausted) {
			t.Fatalf("unexpected error: %v", err)
		}

		if calls != 1 {
			t.Fatal("parent deadline was ignored")
		}
	})
}

func TestExecuteWithRetryCancellationDuringWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parent, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		go func() {
			time.Sleep(50 * time.Millisecond)
			cancel()
		}()

		calls := 0
		start := time.Now()

		upstream := &HTTPError{
			StatusCode: http.StatusServiceUnavailable,
		}

		_, err := executeWithRetry(
			parent,
			executorTestPolicy(),
			DefaultRetryBudget(),
			func(ctx context.Context) (int, error) {
				calls++
				return 0, upstream
			},
		)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

		if !errors.Is(err, upstream) {
			t.Fatal("upstream error was lost")
		}

		if calls != 1 {
			t.Fatal("request dispatched after cancellation")
		}

		if time.Since(start) != 50*time.Millisecond {
			t.Fatal("waiting was not interrupted")
		}
	})
}

func TestExecuteWithRetryOperationTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		budget := RetryBudget{
			OperationTimeout: 100 * time.Millisecond,
			MinAttemptBudget: 10 * time.Millisecond,
		}

		calls := 0
		start := time.Now()

		_, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			budget,
			func(ctx context.Context) (int, error) {
				calls++

				<-ctx.Done()

				return 0, ctx.Err()
			},
		)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected error: %v", err)
		}

		if calls != 1 {
			t.Fatal("expired operation was retried")
		}

		if time.Since(start) != budget.OperationTimeout {
			t.Fatal("operation timeout was not respected")
		}
	})
}

func TestExecuteWithRetryCancelledBeforeExecution(t *testing.T) {
	parent, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	calls := 0

	_, err := executeWithRetry(
		parent,
		executorTestPolicy(),
		DefaultRetryBudget(),
		func(ctx context.Context) (int, error) {
			calls++
			return 42, nil
		},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls != 0 {
		t.Fatal("cancelled operation was executed")
	}
}

func TestExecuteWithRetrySuccessAfterCancellation(t *testing.T) {
	parent, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	result, err := executeWithRetry(
		parent,
		executorTestPolicy(),
		DefaultRetryBudget(),
		func(ctx context.Context) (int, error) {
			cancel()
			return 42, nil
		},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if result != 0 {
		t.Fatal("success returned after observed cancellation")
	}
}

func TestExecuteWithRetryNullableSuccess(t *testing.T) {
	calls := 0

	result, err := executeWithRetry(
		context.Background(),
		executorTestPolicy(),
		DefaultRetryBudget(),
		func(ctx context.Context) (*int, error) {
			calls++
			return nil, nil
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if result != nil || calls != 1 {
		t.Fatal("nullable success was incorrectly retried")
	}
}

func TestExecuteWithRetryInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		parent context.Context
		policy RetryPolicy
		budget RetryBudget
	}{
		{
			name:   "nil context",
			parent: nil,
			policy: executorTestPolicy(),
			budget: DefaultRetryBudget(),
		},
		{
			name:   "invalid policy",
			parent: context.Background(),
			policy: RetryPolicy{},
			budget: DefaultRetryBudget(),
		},
		{
			name:   "invalid budget",
			parent: context.Background(),
			policy: executorTestPolicy(),
			budget: RetryBudget{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0

			_, err := executeWithRetry(
				tt.parent,
				tt.policy,
				tt.budget,
				func(ctx context.Context) (int, error) {
					calls++
					return 42, nil
				},
			)

			if err == nil || calls != 0 {
				t.Fatal("invalid configuration was accepted")
			}
		})
	}
}

func TestExecuteWithRetryNilOperation(t *testing.T) {
	_, err := executeWithRetry[int](
		context.Background(),
		executorTestPolicy(),
		DefaultRetryBudget(),
		nil,
	)

	if err == nil {
		t.Fatal("nil operation was accepted")
	}
}

func TestExecuteWithRetryOperationContextCleanup(t *testing.T) {
	var operationContext context.Context

	_, err := executeWithRetry(
		context.Background(),
		executorTestPolicy(),
		DefaultRetryBudget(),
		func(ctx context.Context) (int, error) {
			operationContext = ctx
			return 42, nil
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if !errors.Is(operationContext.Err(), context.Canceled) {
		t.Fatal("operation context was not released")
	}
}

func TestExecuteWithRetryLastErrorPreserved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0

		failures := []*HTTPError{
			{
				StatusCode: http.StatusBadGateway,
				RequestID:  "first",
			},
			{
				StatusCode: http.StatusServiceUnavailable,
				RequestID:  "second",
			},
			{
				StatusCode: http.StatusTooManyRequests,
				RequestID:  "third",
			},
		}

		_, err := executeWithRetry(
			context.Background(),
			executorTestPolicy(),
			DefaultRetryBudget(),
			func(ctx context.Context) (int, error) {
				failure := failures[calls]
				calls++

				return 0, failure
			},
		)

		var retryErr *RetryError

		if !errors.As(err, &retryErr) {
			t.Fatal("expected RetryError")
		}

		if retryErr.LastError != failures[2] {
			t.Fatal("most recent upstream error was not preserved")
		}

		if !errors.Is(err, ErrRateLimited) {
			t.Fatal("last HTTP status was lost")
		}
	})
}

func TestExecuteWithRetryConcurrentIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const workers = 100

		results := make(chan error, workers)

		var wg sync.WaitGroup

		for i := 0; i < workers; i++ {
			wg.Add(1)

			go func(id int) {
				defer wg.Done()

				calls := 0

				result, err := executeWithRetry(
					context.Background(),
					executorTestPolicy(),
					DefaultRetryBudget(),
					func(ctx context.Context) (int, error) {
						calls++

						if calls < 3 {
							return 0, &HTTPError{
								StatusCode: http.StatusServiceUnavailable,
							}
						}

						return id, nil
					},
				)

				if err != nil {
					results <- err
					return
				}

				if result != id || calls != 3 {
					results <- fmt.Errorf(
						"worker=%d result=%d calls=%d",
						id,
						result,
						calls,
					)
					return
				}

				results <- nil
			}(i)
		}

		wg.Wait()
		close(results)

		count := 0

		for err := range results {
			if err != nil {
				t.Error(err)
			}

			count++
		}

		if count != workers {
			t.Fatalf(
				"received %d results, want %d",
				count,
				workers,
			)
		}
	})
}

func TestExecuteWithRetryAttemptLimitInvariant(t *testing.T) {
	for maximum := 1; maximum <= MaxAllowedAttempts; maximum++ {
		for successAt := 1; successAt <= maximum+1; successAt++ {
			t.Run(
				fmt.Sprintf(
					"maximum=%d/success=%d",
					maximum,
					successAt,
				),
				func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						policy := executorTestPolicy()
						policy.MaxAttempts = maximum
						policy.InitialBackoff = time.Millisecond
						policy.MaxBackoff = 10 * time.Millisecond

						calls := 0

						result, err := executeWithRetry(
							context.Background(),
							policy,
							DefaultRetryBudget(),
							func(ctx context.Context) (int, error) {
								calls++

								if calls == successAt {
									return calls, nil
								}

								return 0, &HTTPError{
									StatusCode: http.StatusServiceUnavailable,
								}
							},
						)

						if calls > maximum {
							t.Fatal("maximum attempts exceeded")
						}

						if successAt <= maximum {
							if err != nil ||
								result != successAt ||
								calls != successAt {
								t.Fatal("successful recovery invariant violated")
							}

							return
						}

						if !errors.Is(
							err,
							ErrRetryAttemptsExhausted,
						) {
							t.Fatalf(
								"unexpected error: %v",
								err,
							)
						}

						if calls != maximum {
							t.Fatal("attempt exhaustion invariant violated")
						}
					})
				},
			)
		}
	}
}
