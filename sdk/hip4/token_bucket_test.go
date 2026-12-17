package hip4

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func newTestTokenBucket(t *testing.T) *tokenBucket {
	t.Helper()
	bucket, err := newTokenBucket(DefaultRateLimitConfig())
	if err != nil {
		t.Fatal(err)
	}
	return bucket
}

func TestTokenBucketInvalidConfig(t *testing.T) {
	config := DefaultRateLimitConfig()
	config.BurstWeight = 0
	bucket, err := newTokenBucket(config)
	var configErr *RateLimitConfigError
	if bucket != nil || !errors.As(err, &configErr) {
		t.Fatalf("bucket=%v error=%v, want typed configuration error", bucket, err)
	}
}

func TestTokenBucketConfigIsolation(t *testing.T) {
	config := DefaultRateLimitConfig()
	want := config
	bucket, err := newTokenBucket(config)
	if err != nil {
		t.Fatal(err)
	}
	config.BurstWeight++
	copy := bucket.Config()
	copy.WeightPerMinute++
	if bucket.Config() != want || config == want || copy == want {
		t.Fatalf("bucket configuration changed: got %+v, want %+v", bucket.Config(), want)
	}
}

func TestTokenBucketImmediateWeightedAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)
		for _, weight := range []int{-1, 0, 41} {
			if ok, err := bucket.TryAcquire(weight); ok || err == nil {
				t.Errorf("weight=%d admitted=%v error=%v, want rejection", weight, ok, err)
			}
		}
		for _, weight := range []int{20, 2, 18} {
			if ok, err := bucket.TryAcquire(weight); !ok || err != nil {
				t.Fatalf("weight=%d admitted=%v error=%v, want admission", weight, ok, err)
			}
		}
		if ok, err := bucket.TryAcquire(1); ok || err != nil {
			t.Fatalf("admitted=%v error=%v, want insufficient capacity", ok, err)
		}
	})
}

func TestTokenBucketConcurrentImmediateAcquisition(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := newTestTokenBucket(t)
		const workers = 100
		const weight = 2
		start := make(chan struct{})
		var admitted atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				ok, err := bucket.TryAcquire(weight)
				if err != nil {
					t.Error(err)
					return
				}
				if ok {
					admitted.Add(1)
				}
			}()
		}
		close(start)
		wg.Wait()
		if got, want := int(admitted.Load()), bucket.Config().BurstWeight/weight; got != want {
			t.Fatalf("admitted=%d, want %d", got, want)
		}
	})
}
