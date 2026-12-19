package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

type priceBar struct {
	Time  int64  `json:"time"`
	Open  string `json:"open"`
	High  string `json:"high"`
	Low   string `json:"low"`
	Close string `json:"close"`
}
type chartData struct {
	Provider string     `json:"provider"`
	Symbol   string     `json:"symbol"`
	Interval int64      `json:"intervalMs"`
	State    string     `json:"state"`
	Observed time.Time  `json:"observedAt,omitzero"`
	Bars     []priceBar `json:"bars,omitempty"`
}

func geckoStep(days string) int64 {
	switch days {
	case "1":
		return 1800000
	case "7", "30":
		return 14400000
	}
	return 0
}

// CoinGecko timestamps are close boundaries. Keep original prices and shift
// the time to the opening boundary. Missing buckets remain absent.
func geckoBars(raw []byte, days string, now int64) []priceBar {
	step := geckoStep(days)
	count, _ := strconv.Atoi(days)
	span := int64(count) * 86400000
	var rows [][]json.RawMessage
	if step == 0 || json.Unmarshal(raw, &rows) != nil || len(rows) == 0 || int64(len(rows)) > span/step+1 {
		return nil
	}
	bars := make([]priceBar, 0, len(rows))
	var last int64
	for _, row := range rows {
		var end int64
		if len(row) != 5 || json.Unmarshal(row[0], &end) != nil || end <= last || end%step != 0 || end > now+2000 || end < now-span-step {
			return nil
		}
		last = end
		var p [4]hip4.Decimal
		for j := range p {
			p[j] = hip4.Decimal(assetDecimal(row[j+1], false))
			if cmp, e := p[j].Cmp("0"); e != nil || cmp <= 0 {
				return nil
			}
		}
		for _, v := range []hip4.Decimal{p[0], p[3]} {
			lo, _ := v.Cmp(p[2])
			hi, _ := v.Cmp(p[1])
			if lo < 0 || hi > 0 {
				return nil
			}
		}
		bars = append(bars, priceBar{end - step, string(p[0]), string(p[1]), string(p[2]), string(p[3])})
	}
	return bars
}

func (c *geckoClient) ohlc(root context.Context, w http.ResponseWriter, r *http.Request, symbol, days string) {
	step := geckoStep(days)
	if assetIDs[symbol] == "" || step == 0 {
		apiError(w, 404, "Unknown chart")
		return
	}
	data := chartData{Provider: "coingecko", Symbol: symbol, Interval: step, State: "unavailable"}
	if c != nil {
		ttl := time.Duration(step) * time.Millisecond / 2
		result, _, ok := c.cache.get(r.Context(), root, symbol+"/ohlc/"+days, ttl, func(ctx context.Context) cachedRead {
			raw := c.fetch(ctx, symbol, days)
			now := time.Now().UTC()
			bars := geckoBars(raw, days, now.UnixMilli())
			if len(bars) == 0 {
				return cachedRead{}
			}
			body, _ := json.Marshal(chartData{Provider: "coingecko", Symbol: symbol, Interval: step, Observed: now, Bars: bars})
			return cachedRead{code: 200, body: body}
		})
		if ok && result.code == 200 {
			json.Unmarshal(result.body, &data)
		}
	}
	writeChart(w, data)
}

func writeChart(w http.ResponseWriter, data chartData) {
	data.State = "unavailable"
	if n := len(data.Bars); n > 0 {
		data.State = "fresh"
		age := time.Now().UnixMilli() - data.Bars[n-1].Time
		if age > 2*data.Interval+60000 || data.Provider == "hyperliquid-perp" && time.Since(data.Observed) > 90*time.Second {
			data.State = "stale"
		}
	}
	json.NewEncoder(w).Encode(data)
}

func bar(v hip4.PerpCandle) priceBar {
	return priceBar{int64(v.Start), string(v.Open), string(v.High), string(v.Low), string(v.Close)}
}

type pulseFeed struct {
	client  *hip4.Client
	cache   *readCache
	mu      sync.Mutex
	running bool
	demand  time.Time
	latest  map[string]chartData
}

// One shared connection, started on demand. Stop on shutdown or after idle.
func (f *pulseFeed) watch(root context.Context) {
	defer func() { f.mu.Lock(); f.running = false; f.latest = nil; f.mu.Unlock() }()
	client, e := hip4.NewStreamClient(hip4.StreamConfig{Network: hip4.Mainnet})
	if e != nil {
		return
	}
	for root.Err() == nil {
		ctx, stop := context.WithCancel(root)
		check := time.AfterFunc(time.Minute, func() {
			f.mu.Lock()
			idle := time.Since(f.demand) >= time.Minute
			f.mu.Unlock()
			if idle {
				stop()
			}
		})
		err := client.WatchPerpCandles(ctx, func(v hip4.PerpCandle) {
			now := time.Now().UTC()
			f.mu.Lock()
			defer f.mu.Unlock()
			if time.Since(f.demand) > time.Minute {
				stop()
				return
			}
			step := int64(hip4.PerpIntervalMillis(v.Coin, v.Interval))
			if now.UnixMilli()-int64(v.Start) >= step+2000 {
				return
			}
			key := string(v.Coin) + "/" + v.Interval
			old := f.latest[key]
			if len(old.Bars) > 0 && old.Bars[0].Time > int64(v.Start) {
				return
			}
			f.latest[key] = chartData{"hyperliquid-perp", string(v.Coin), step, "fresh", now, []priceBar{bar(v)}}
		})
		check.Stop()
		stop()
		f.mu.Lock()
		f.latest = map[string]chartData{}
		idle := time.Since(f.demand) > time.Minute
		f.mu.Unlock()
		if idle || err == nil {
			return
		}
		select {
		case <-root.Done():
			return
		case <-time.After(15 * time.Second):
		}
	}
}

func (f *pulseFeed) serve(root context.Context, w http.ResponseWriter, r *http.Request, symbol, interval, page string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	d := int64(hip4.PerpIntervalMillis(hip4.Coin(symbol), interval))
	if d == 0 || page != "live" && (len(page) != 1 || page[0] < '0' || page[0] > '4') {
		apiError(w, 404, "Unknown perpetual chart")
		return
	}
	out := chartData{Provider: "hyperliquid-perp", Symbol: symbol, Interval: d}
	if f == nil {
		writeChart(w, out)
		return
	}
	key := symbol + "/" + interval
	if page == "live" {
		f.mu.Lock()
		f.demand = time.Now()
		if !f.running {
			f.running = true
			f.latest = map[string]chartData{}
			go f.watch(root)
		}
		if v, ok := f.latest[key]; ok && time.Since(v.Observed) < 30*time.Second {
			out = v
		}
		f.mu.Unlock()
		writeChart(w, out)
		return
	}
	// Adjacent pages overlap to tolerate a boundary roll during navigation.
	now := time.Now().UnixMilli()
	end := now - int64(page[0]-'0')*990*d
	start := end - end%d - 999*d
	ttl := time.Minute
	if page != "0" {
		ttl = min(time.Duration(d)*time.Millisecond*4, time.Hour)
	}
	result, _, ok := f.cache.get(r.Context(), root, key+"/"+page+"/"+strconv.FormatInt(now/d, 10), ttl, func(ctx context.Context) cachedRead {
		rows, e := f.client.PerpCandles(ctx, hip4.Coin(symbol), interval, uint64(start), uint64(end))
		if e != nil || len(rows) == 0 {
			return cachedRead{}
		}
		v := chartData{Provider: "hyperliquid-perp", Symbol: symbol, Interval: d, Observed: time.Now().UTC()}
		for _, row := range rows {
			v.Bars = append(v.Bars, bar(row))
		}
		body, _ := json.Marshal(v)
		return cachedRead{code: 200, body: body}
	})
	if ok && result.code == 200 {
		json.Unmarshal(result.body, &out)
	}
	writeChart(w, out)
}
