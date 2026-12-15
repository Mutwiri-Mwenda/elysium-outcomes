package hip4

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestOutcomeMetaHistoricalFixtures(t *testing.T) {
	for _, tt := range []struct {
		network                     Network
		count, questions, deployers int
		id                          OutcomeID
	}{
		{Mainnet, 322, 27, 4, 62958},
		{Testnet, 723, 131, 105, 17209},
	} {
		t.Run(string(tt.network), func(t *testing.T) {
			var calls atomic.Int64
			fixture := bytes.TrimSpace(readDomainFixture(t, string(tt.network)+"-outcome-meta.json"))
			body := append([]byte(`{"futureMetadata":{"counter":9007199254740993},`), fixture[1:]...)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				data, err := io.ReadAll(r.Body)
				if err != nil || r.Method != http.MethodPost || r.URL.Path != "/info" ||
					string(data) != `{"type":"outcomeMeta"}` || r.Header.Get("Content-Type") != "application/json" {
					t.Errorf("unexpected metadata request: %s %s, body=%q, err=%v", r.Method, r.URL.Path, data, err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.Write(body)
			}))
			defer server.Close()
			client, err := newIsolatedFixtureClient(t, Config{Network: tt.network, BaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			got, err := client.OutcomeMeta(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got.Network != tt.network || got.BaseURL != server.URL ||
				got.RetrievedAt.Before(start) || got.RetrievedAt.After(time.Now()) {
				t.Fatalf("unexpected snapshot provenance: network=%s url=%s time=%s", got.Network, got.BaseURL, got.RetrievedAt)
			}
			questions, _ := got.Metadata.Questions.Get()
			deployers, _ := got.Metadata.Deployers.Get()
			feeScale, ok := got.Metadata.FeeScale.Get()
			if len(got.Metadata.Outcomes) != tt.count || len(questions) != tt.questions ||
				len(deployers) != tt.deployers || !ok || feeScale != "1.0" {
				t.Fatal("historical fixture content was lost")
			}
			if _, ok := got.FindOutcome(tt.id); !ok {
				t.Fatalf("outcome %d absent from snapshot", tt.id)
			}
			if tt.network == Testnet {
				q, ok := got.FindQuestion(1283)
				if !ok || q.ID != 1283 {
					t.Fatal("grouped question was lost")
				}
				for _, want := range []struct {
					id   OutcomeID
					role QuestionRole
				}{
					{17207, QuestionFallback}, {17209, QuestionNamed}, {17208, QuestionSettledNamed},
				} {
					if !slices.Contains(got.QuestionLinks(want.id), OutcomeQuestionLink{1283, want.role}) {
						t.Errorf("outcome %d lost %s reference to 1283", want.id, want.role)
					}
				}
				if _, found := got.FindOutcome(17208); found {
					t.Fatal("lookup synthesized a historical definition")
				}
			}
			if _, found := got.FindQuestion(math.MaxUint64); found || len(got.QuestionLinks(math.MaxUint64)) != 0 {
				t.Fatal("lookup synthesized a question reference")
			}
			raw := got.RawJSON()
			if !bytes.Equal(body, raw) {
				t.Fatal("captured JSON lost future metadata or numeric precision")
			}
			raw[0] = '!'
			got.Metadata.Outcomes[0].Name = "local edit"
			if !bytes.Equal(body, got.RawJSON()) || calls.Load() != 1 {
				t.Fatal("local edits or lookups changed the captured response or made a network request")
			}
			requireAdmittedClientClean(t, client)
		})
	}
}

func TestOutcomeMetaRetryChargesEveryAttempt(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil || string(data) != `{"type":"outcomeMeta"}` {
			t.Errorf("request bytes changed: %q, %v", data, err)
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, `{"outcomes":[]}`)
	}))
	defer server.Close()
	config := DefaultRateLimitConfig()
	config.WeightPerMinute = 1
	config.BurstWeight = 40
	client := newAdmittedTestClient(t, server, config, 2)
	begin := time.Now()
	if _, err := client.OutcomeMeta(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", calls.Load())
	}
	snapshot := requireAdmissionSnapshot(t, client.RateLimiter().controller)
	refill := time.Since(begin).Seconds() * config.RefillRate()
	if snapshot.Tokens < 0 || snapshot.Tokens > refill+1e-9 || refill >= 1 {
		t.Fatalf("expected two independent 20-unit debits, tokens = %v, refill <= %v", snapshot.Tokens, refill)
	}
	requireAdmittedClientClean(t, client)
}

func TestOutcomeMetaResponseFailures(t *testing.T) {
	for _, tt := range []struct {
		name   string
		body   string
		status int
		limit  int64
		want   error
	}{
		{"null", "null", 200, 0, ErrUnexpectedNull},
		{"malformed", `{"outcomes":`, 200, 0, ErrInvalidResponse},
		{"duplicate outcome", `{"outcomes":[` + testOutcomeDefinition + `,` + testOutcomeDefinition + `]}`, 200, 0, ErrInvalidDomainModel},
		{"duplicate question", `{"outcomes":[],"questions":[` + testQuestionDefinition + `,` + testQuestionDefinition + `]}`, 200, 0, ErrInvalidDomainModel},
		{"invalid financial scale", `{"outcomes":[],"feeScale":"NaN"}`, 200, 0, ErrInvalidDomainModel},
		{"oversize", `{"outcomes":[]}`, 200, 8, ErrResponseTooLarge},
		{"rate limit", `{"error":"limited"}`, 429, 0, ErrRateLimited},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if tt.status == 429 {
					w.Header().Set("Retry-After", "2")
				}
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
			}))
			defer server.Close()
			policy := DefaultRetryPolicy()
			if tt.status == 429 {
				policy.MaxAttempts = 1
			}
			client, err := newIsolatedFixtureClient(t, Config{
				Network: Testnet, BaseURL: server.URL, RetryPolicy: &policy, MaxResponseSize: tt.limit,
			})
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			got, err := client.OutcomeMeta(context.Background())
			if got != nil || !errors.Is(err, tt.want) || calls.Load() != 1 {
				t.Fatalf("snapshot=%v error=%v calls=%d, want one failed attempt: %v", got, err, calls.Load(), tt.want)
			}
			if tt.want == ErrInvalidDomainModel {
				var modelErr *ModelError
				if !errors.As(err, &modelErr) || !errors.Is(err, ErrInvalidResponse) {
					t.Fatalf("decode did not preserve the model cause: %v", err)
				}
			}
			if tt.status == 429 {
				snapshot := requireAdmissionSnapshot(t, client.RateLimiter().controller)
				if snapshot.CooldownUntil.Before(start.Add(2*time.Second)) || !errors.Is(err, ErrRetryAttemptsExhausted) {
					t.Fatalf("final attempt lost cooldown or exhaustion: %v, %+v", err, snapshot)
				}
			}
			requireAdmittedClientClean(t, client)
		})
	}
}

func TestOutcomeMetaContext(t *testing.T) {
	t.Run("cancel active HTTP", func(t *testing.T) {
		started := make(chan struct{})
		stop := make(chan struct{})
		var calls atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) != 1 {
				t.Error("cancelled read retried")
				return
			}
			io.Copy(io.Discard, r.Body)
			close(started)
			select {
			case <-r.Context().Done():
			case <-stop:
			}
		}))
		defer server.Close()
		defer close(stop)
		client := newAdmittedTestClient(t, server, DefaultRateLimitConfig(), 2)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := client.OutcomeMeta(ctx)
			done <- err
		}()
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("HTTP attempt never started")
		}
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) || calls.Load() != 1 {
				t.Fatalf("calls=%d error=%v", calls.Load(), err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("cancelled HTTP attempt did not return")
		}
		requireAdmittedClientClean(t, client)
	})
	t.Run("operation deadline in cooldown", func(t *testing.T) {
		var calls atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
		defer server.Close()
		budget := RetryBudget{OperationTimeout: 20 * time.Millisecond, MinAttemptBudget: time.Millisecond}
		client, err := newIsolatedFixtureClient(t, Config{Network: Mainnet, BaseURL: server.URL, RetryBudget: &budget})
		if err != nil {
			t.Fatal(err)
		}
		if err := client.RateLimiter().controller.Observe(cooldown429("5")); err != nil {
			t.Fatal(err)
		}
		if _, err := client.OutcomeMeta(context.Background()); !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 0 {
			t.Fatalf("deadline reached transport: calls=%d error=%v", calls.Load(), err)
		}
		requireAdmittedClientClean(t, client)
	})
}

func BenchmarkOutcomeSnapshot(b *testing.B) {
	fixture := readDomainFixture(b, "testnet-outcome-meta.json")
	b.Run("decode", func(b *testing.B) {
		b.SetBytes(int64(len(fixture)))
		b.ReportAllocs()
		for b.Loop() {
			var decoded outcomeMetadataResponse
			if err := json.Unmarshal(fixture, &decoded); err != nil {
				b.Fatal(err)
			}
		}
	})
	var decoded outcomeMetadataResponse
	if err := json.Unmarshal(fixture, &decoded); err != nil {
		b.Fatal(err)
	}
	snapshot := OutcomeSnapshot{Metadata: decoded.metadata}
	questions, _ := snapshot.Metadata.Questions.Get()
	b.Run("find-outcome-last", func(b *testing.B) {
		id := snapshot.Metadata.Outcomes[len(snapshot.Metadata.Outcomes)-1].ID
		b.ReportAllocs()
		for b.Loop() {
			if _, ok := snapshot.FindOutcome(id); !ok {
				b.Fatal("missing outcome")
			}
		}
	})
	b.Run("find-question-last", func(b *testing.B) {
		id := questions[len(questions)-1].ID
		b.ReportAllocs()
		for b.Loop() {
			if _, ok := snapshot.FindQuestion(id); !ok {
				b.Fatal("missing question")
			}
		}
	})
}
