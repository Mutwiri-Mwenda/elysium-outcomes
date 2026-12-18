package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

type controlledMarketFeed struct {
	state       hip4.MarketWorkerState
	mu          sync.Mutex
	observation hip4.MarketObservation
	has         bool
	connected   bool
	subscribers map[*controlledMarketSubscription]struct{}
	opened      atomic.Int32
	closed      atomic.Int32
}
type controlledMarketSubscription struct {
	network  hip4.Network
	encoding hip4.OutcomeEncoding
	feed     *controlledMarketFeed
	updates  chan struct{}
	once     sync.Once
}

func (s *controlledMarketSubscription) Updates() <-chan struct{} { return s.updates }
func (s *controlledMarketSubscription) Latest() (hip4.MarketObservation, bool) {
	s.feed.mu.Lock()
	defer s.feed.mu.Unlock()
	observation := s.feed.observation
	observation.Book.Network = s.network
	observation.Book.Coin, _ = s.encoding.Coin()
	observation.Fresh = observation.Fresh && time.Since(observation.ReceivedAt) <= 15*time.Second
	return observation, s.feed.has
}
func (s *controlledMarketSubscription) Close() {
	s.once.Do(func() { s.feed.mu.Lock(); delete(s.feed.subscribers, s); s.feed.mu.Unlock(); s.feed.closed.Add(1) })
}
func (f *controlledMarketFeed) Subscribe(_ context.Context, network hip4.Network, encoding hip4.OutcomeEncoding) (marketFeedSubscription, error) {
	s := &controlledMarketSubscription{feed: f, updates: make(chan struct{}, 1), network: network, encoding: encoding}
	f.mu.Lock()
	if f.subscribers == nil {
		f.subscribers = map[*controlledMarketSubscription]struct{}{}
	}
	f.subscribers[s] = struct{}{}
	f.mu.Unlock()
	f.opened.Add(1)
	return s, nil
}
func (f *controlledMarketFeed) Status(n hip4.Network) (hip4.MarketNetworkStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	state := f.state
	if state == "" {
		state = hip4.MarketWorkerRunning
	}
	generation := uint64(0)
	if f.has || f.connected {
		generation = 1
	}
	return hip4.MarketNetworkStatus{Network: n, State: state, Connected: f.connected, ConnectionGeneration: generation}, nil
}
func (f *controlledMarketFeed) publish(book hip4.OrderBook, connected bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.observation = hip4.MarketObservation{Book: book, ReceivedAt: time.Now(), Fresh: connected, Generation: 1, InterestGeneration: 1}
	f.has = true
	f.connected = connected
	for s := range f.subscribers {
		select {
		case s.updates <- struct{}{}:
		default:
		}
	}
}
func controlledBook(price hip4.Decimal) hip4.OrderBook {
	return hip4.OrderBook{Network: hip4.Testnet, Coin: "#110741", Time: uint64(time.Now().UnixMilli()), Levels: [2][]hip4.BookLevel{{{Price: price, Quantity: "9007199254740993", OrderCount: 1}}, {{Price: "0.60", Quantity: "2.00", OrderCount: 1}}}}
}
func readMarketEvent(t *testing.T, reader *bufio.Reader) marketStreamEvent {
	t.Helper()
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(line, "data: ") {
			var event marketStreamEvent
			if err := json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data: "))), &event); err != nil {
				t.Fatal(err)
			}
			return event
		}
	}
}

func TestMarketSSEUpdatesAndDisconnectCleanup(t *testing.T) {
	root, cancel := context.WithCancel(context.Background())
	defer cancel()
	feed := &controlledMarketFeed{}
	service := &marketStreamService{stream: feed, root: root, slots: make(chan struct{}, 2)}
	ops := newOperations(slog.New(slog.NewTextHandler(io.Discard, nil)))
	server := httptest.NewServer(ops.handler(root, api{marketStream: service}))
	defer server.Close()
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/markets/11074/book/1/stream?network=testnet", nil)
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.Header.Get("Content-Type") != "text/event-stream" || response.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal("SSE headers absent")
	}
	reader := bufio.NewReader(response.Body)
	initial := readMarketEvent(t, reader)
	if initial.State != "connecting" || initial.Connected || initial.Fresh {
		t.Fatal("worker mistaken for live connection")
	}
	for _, price := range []hip4.Decimal{"0.40", "0.50"} {
		feed.publish(controlledBook(price), true)
		event := readMarketEvent(t, reader)
		if event.State != "live" || event.Data["bestBid"] != string(price) || event.Data["bidDepth"] != "9007199254740993" || event.Network != hip4.Testnet || event.Encoding != "110741" {
			t.Fatalf("incorrect event: %+v", event)
		}
	}
	feed.publish(controlledBook("0.50"), false)
	event := readMarketEvent(t, reader)
	if event.State != "reconnecting" || event.Fresh || event.Connected {
		t.Fatal("disconnect stayed live")
	}
	cancel()
	response.Body.Close()
	deadline := time.After(time.Second)
	for feed.closed.Load() != 1 {
		select {
		case <-deadline:
			t.Fatal("shutdown leaked subscriber")
		case <-time.After(time.Millisecond):
		}
	}
	if len(service.slots) != 0 {
		t.Fatal("shutdown leaked client slot")
	}
}

func TestMarketSSEFixtureAndIdentity(t *testing.T) {
	a := api{fixture: true, marketStream: &marketStreamService{root: context.Background(), slots: make(chan struct{}, 1)}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.serveMarketStream(w, r, hip4.Mainnet) }))
	defer server.Close()
	response, err := http.Get(server.URL + "/api/markets/62958/book/0/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	event := readMarketEvent(t, bufio.NewReader(response.Body))
	if event.Mode != "fixture" || event.State != "unavailable" || event.Fresh || event.Data != nil {
		t.Fatal("fixture advertised live data")
	}
	for _, path := range []string{"/api/markets/01/book/0/stream", "/api/markets/1/book/2/stream", "/api/markets/18446744073709551615/book/0/stream", "/api/markets/1/book/0/stream/extra"} {
		r, e := http.Get(server.URL + path)
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		if r.StatusCode != 400 {
			t.Fatalf("invalid identity accepted %s", path)
		}
	}
}

func TestMarketSSEAdmissionAndBookShapes(t *testing.T) {
	service := &marketStreamService{root: context.Background(), slots: make(chan struct{}, 1)}
	service.slots <- struct{}{}
	recorder := httptest.NewRecorder()
	api{fixture: true, marketStream: service}.serveMarketStream(recorder, httptest.NewRequest("GET", "/api/markets/1/book/0/stream", nil), hip4.Mainnet)
	if recorder.Code != 503 {
		t.Fatal("client capacity bypassed")
	}
	book := controlledBook("0.7")
	if bookData(book)["bookState"] != "crossed" || fmt.Sprint(bookData(book)["spread"]) != "-0.1" {
		t.Fatal("crossed book hidden")
	}
	book.Levels[0] = nil
	if bookData(book)["bookState"] != "one-sided" || bookData(book)["midpoint"] != nil {
		t.Fatal("one-sided midpoint fabricated")
	}
	book.Levels[1] = nil
	if bookData(book)["bookState"] != "empty" {
		t.Fatal("empty book hidden")
	}
}

type stalledStreamWriter struct {
	header   http.Header
	deadline time.Time
}

func (w *stalledStreamWriter) Header() http.Header       { return w.header }
func (w *stalledStreamWriter) WriteHeader(int)           {}
func (w *stalledStreamWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func (w *stalledStreamWriter) SetWriteDeadline(deadline time.Time) error {
	w.deadline = deadline
	return nil
}
func (w *stalledStreamWriter) Flush() {}
func TestMarketSSEStalledWriterReleasesResources(t *testing.T) {
	feed := &controlledMarketFeed{}
	service := &marketStreamService{root: context.Background(), stream: feed, slots: make(chan struct{}, 1)}
	writer := &stalledStreamWriter{header: make(http.Header)}
	api{marketStream: service}.serveMarketStream(writer, httptest.NewRequest("GET", "/api/markets/11074/book/1/stream", nil), hip4.Testnet)
	if writer.deadline.IsZero() || time.Until(writer.deadline) > 5*time.Second {
		t.Fatal("SSE write not bounded")
	}
	if feed.closed.Load() != 1 || len(service.slots) != 0 {
		t.Fatal("stalled writer retained resources")
	}
}
func TestMarketSSEInitialStaleAndTerminalState(t *testing.T) {
	for _, state := range []hip4.MarketWorkerState{hip4.MarketWorkerRunning, hip4.MarketWorkerFailed} {
		t.Run(string(state), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			feed := &controlledMarketFeed{state: state}
			feed.publish(controlledBook("0.40"), state != hip4.MarketWorkerFailed)
			feed.mu.Lock()
			feed.observation.ReceivedAt = time.Now().Add(-time.Minute)
			feed.mu.Unlock()
			service := &marketStreamService{root: ctx, stream: feed, slots: make(chan struct{}, 1)}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				api{marketStream: service}.serveMarketStream(w, r, hip4.Testnet)
			}))
			defer server.Close()
			response, err := http.Get(server.URL + "/api/markets/11074/book/1/stream")
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			event := readMarketEvent(t, bufio.NewReader(response.Body))
			expected := "stale"
			if state == hip4.MarketWorkerFailed {
				expected = "failed"
			}
			if event.State != expected || event.Fresh || event.Data == nil {
				t.Fatalf("cached observation misrepresented %+v", event)
			}
			cancel()
			response.Body.Close()
		})
	}
}

func TestMarketSSEConnectionGenerationFence(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	feed := &controlledMarketFeed{}
	feed.publish(controlledBook("0.40"), true)
	feed.mu.Lock()
	feed.observation.Generation = 2
	feed.mu.Unlock()
	service := &marketStreamService{root: ctx, stream: feed, slots: make(chan struct{}, 1)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api{marketStream: service}.serveMarketStream(w, r, hip4.Testnet)
	}))
	defer server.Close()
	response, err := http.Get(server.URL + "/api/markets/11074/book/1/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	event := readMarketEvent(t, bufio.NewReader(response.Body))
	if event.Fresh || event.State != "stale" {
		t.Fatal("mixed status and observation generations marked live")
	}
	cancel()
	response.Body.Close()
}
