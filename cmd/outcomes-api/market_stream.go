package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/markethistory"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

// One service per application, never one upstream stream per browser.
type marketStreamService struct {
	history *markethistory.Store
	stream  marketFeed
	slots   chan struct{}
	root    context.Context
}

type marketStreamEvent struct {
	Network              hip4.Network   `json:"network"`
	Outcome              string         `json:"outcome"`
	Side                 string         `json:"side"`
	Encoding             string         `json:"encoding"`
	Coin                 hip4.Coin      `json:"coin"`
	State                string         `json:"state"`
	Connected            bool           `json:"connected"`
	Fresh                bool           `json:"fresh"`
	ConnectionGeneration string         `json:"connectionGeneration"`
	InterestGeneration   string         `json:"interestGeneration"`
	ReceivedAt           *time.Time     `json:"receivedAt"`
	Mode                 string         `json:"mode"`
	Provenance           map[string]any `json:"provenance"`
	Data                 map[string]any `json:"data"`
}

func streamIdentity(path string) (string, string, hip4.OutcomeEncoding, error) {
	p := strings.Split(strings.TrimPrefix(path, "/api/"), "/")
	if len(p) != 5 || p[0] != "markets" || p[2] != "book" || p[4] != "stream" {
		return "", "", 0, fmt.Errorf("invalid stream path")
	}
	id, err := strconv.ParseUint(p[1], 10, 64)
	if err != nil || strconv.FormatUint(id, 10) != p[1] || (p[3] != "0" && p[3] != "1") {
		return "", "", 0, fmt.Errorf("invalid outcome or side")
	}
	side, _ := strconv.ParseUint(p[3], 10, 8)
	encoding, err := hip4.EncodeOutcome(hip4.OutcomeID(id), hip4.SideIndex(side))
	return p[1], p[3], encoding, err
}

func (a api) serveMarketStream(w http.ResponseWriter, r *http.Request, network hip4.Network) {
	id, side, encoding, err := streamIdentity(r.URL.Path)
	if err != nil {
		jsonError(w, 400, "Invalid market stream identity")
		return
	}
	if a.marketStream == nil {
		jsonError(w, 503, "Market stream unavailable")
		return
	}
	service := a.marketStream
	held := false
	releaseSlot := func() {
		if held {
			<-service.slots
			held = false
		}
	}
	select {
	case service.slots <- struct{}{}:
		held = true
		defer releaseSlot()
	default:
		jsonError(w, 503, "Market stream capacity reached")
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(service.root, cancel)
	defer stop()
	coin, _ := encoding.Coin()
	event := marketStreamEvent{Network: network, Outcome: id, Side: side, Encoding: strconv.FormatUint(uint64(encoding), 10), Coin: coin, Mode: "upstream", State: "connecting", Provenance: map[string]any{"provider": "hyperliquid", "kind": "websocket_observation", "sourceTimestamp": nil}}
	var sub marketFeedSubscription
	if a.fixture {
		event.Mode = "fixture"
		event.State = "unavailable"
		event.Provenance = map[string]any{"provider": "hyperliquid", "kind": "historical_fixture", "sourceTimestamp": nil}
	} else {
		if service.stream == nil {
			jsonError(w, 503, "Market stream unavailable")
			return
		}
		sub, err = service.stream.Subscribe(ctx, network, encoding)
		if err != nil {
			jsonError(w, 503, "Market subscription unavailable")
			return
		}
		// Subscriber closure is observable; release the finished writer slot first.
		defer func() { releaseSlot(); sub.Close() }()
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	var pendingHistory *hip4.MarketObservation
	send := func() error {
		if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return err
		}
		data, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "event: market\ndata: %s\n\n", data); err != nil {
			return err
		}
		err = controller.Flush()
		// Flush the live observation before touching durable storage. Local
		// disk latency never delays the freshness state of the sent event.
		if err == nil && service.history != nil && pendingHistory != nil {
			_ = service.history.Record(network, encoding, *pendingHistory)
			pendingHistory = nil
		}
		return err
	}
	update := func() {
		pendingHistory = nil
		status, e := service.stream.Status(network)
		event.State = "connecting"
		event.Fresh = false
		event.Connected = false
		if e != nil {
			event.State = "unavailable"
			return
		}
		event.Connected = status.Connected
		event.ConnectionGeneration = strconv.FormatUint(status.ConnectionGeneration, 10)
		if status.State == hip4.MarketWorkerFailed || status.State == hip4.MarketWorkerStopped {
			event.State = "failed"
		} else if !status.Connected && status.ConnectionGeneration > 0 {
			event.State = "reconnecting"
		} else if status.Connected {
			event.State = "connected"
		}
		if observation, ok := sub.Latest(); ok {
			if observation.Fresh && status.Connected && observation.Generation == status.ConnectionGeneration {
				copy := observation
				pendingHistory = &copy
			}

			event.Data = bookData(observation.Book)
			received := observation.ReceivedAt.UTC()
			event.ReceivedAt = &received
			event.InterestGeneration = strconv.FormatUint(observation.InterestGeneration, 10)
			event.Fresh = observation.Fresh && status.Connected && observation.Generation == status.ConnectionGeneration
			event.Provenance["sourceTimestamp"] = strconv.FormatUint(observation.Book.Time, 10)
			if event.Fresh {
				event.State = "live"
			} else if status.Connected {
				event.State = "stale"
			}
		}
	}
	if sub != nil {
		update()
	}
	if err := send(); err != nil || sub == nil || event.State == "failed" || event.State == "unavailable" {
		return
	}
	// Notifications coalesce in the SDK. Every write has a deadline; slow clients
	// cannot create a growing queue or block upstream readers.
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Updates():
			update()
			if err := send(); err != nil {
				return
			}
		case <-ticker.C:
			update()
			if err := send(); err != nil {
				return
			}
		}
		if event.State == "failed" {
			return
		}
	}
}

func bookData(book hip4.OrderBook) map[string]any {
	level := func(rows []hip4.BookLevel) []map[string]string {
		out := []map[string]string{}
		for _, l := range rows {
			out = append(out, map[string]string{"price": l.Price.String(), "quantity": l.Quantity.String(), "orders": strconv.FormatUint(l.OrderCount, 10)})
		}
		return out
	}
	bookState := "two-sided"
	if len(book.Bids()) == 0 && len(book.Asks()) == 0 {
		bookState = "empty"
	} else if len(book.Bids()) == 0 || len(book.Asks()) == 0 {
		bookState = "one-sided"
	} else if spread, e := book.AbsoluteSpread(); e == nil && strings.HasPrefix(spread.String(), "-") {
		bookState = "crossed"
	}
	data := map[string]any{"bookState": bookState, "coin": book.Coin, "time": strconv.FormatUint(book.Time, 10), "bids": level(book.Bids()), "asks": level(book.Asks())}
	if v, e := book.BestBid(); e == nil {
		data["bestBid"] = v.Price
	}
	if v, e := book.BestAsk(); e == nil {
		data["bestAsk"] = v.Price
	}
	if v, e := book.Midpoint(); e == nil {
		data["midpoint"] = v
	}
	if v, e := book.AbsoluteSpread(); e == nil {
		data["spread"] = v
	}
	if v, e := book.RelativeSpread(6, hip4.RoundHalfEven); e == nil {
		data["relativeSpread"] = v
	}
	for _, side := range []hip4.BookSide{hip4.BookBid, hip4.BookAsk} {
		if v, e := book.Depth(side); e == nil {
			prefix := "bid"
			if side == hip4.BookAsk {
				prefix = "ask"
			}
			data[prefix+"Depth"] = v.Quantity
			data[prefix+"Notional"] = v.Notional
		}
	}
	return data
}

// Narrow read-only interfaces permit deterministic boundary tests without
// adding alternate upstream endpoints or market simulation to the product.
type marketFeedSubscription interface {
	Updates() <-chan struct{}
	Latest() (hip4.MarketObservation, bool)
	Close()
}
type marketFeed interface {
	Subscribe(context.Context, hip4.Network, hip4.OutcomeEncoding) (marketFeedSubscription, error)
	Status(hip4.Network) (hip4.MarketNetworkStatus, error)
}
type sharedMarketFeed struct{ *hip4.MarketStream }

func (s sharedMarketFeed) Subscribe(ctx context.Context, n hip4.Network, e hip4.OutcomeEncoding) (marketFeedSubscription, error) {
	return s.MarketStream.Subscribe(ctx, n, e)
}
