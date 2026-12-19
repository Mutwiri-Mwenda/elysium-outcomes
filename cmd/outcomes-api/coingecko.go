package main

import (
	"context"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/elysium"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"golang.org/x/time/rate"
)

var assetIDs = map[string]string{"BTC": "bitcoin", "ETH": "ethereum", "HYPE": "hyperliquid", "SOL": "solana"}

type referenceAsset struct {
	Symbol    string `json:"symbol"`
	Threshold string `json:"threshold,omitempty"`
}

// Only explicitly observed template fields identify the underlying. A USD
// comparison is context only, never the venue's mark, oracle or settlement.
func assetFor(name, raw string) *referenceAsset {
	f := descriptionFields(raw)
	var symbol, target string
	switch name {
	case "template:binaryPrice":
		d, e := hip4.ParseDescription(name, raw).BinaryPrice()
		if e != nil || f == nil {
			return nil
		}
		symbol, target = string(d.Perp), d.Threshold.String()
	case "template:priceTouch":
		symbol, target = f["perp"], f["target"]
	case "template:scalarPrice":
		symbol = f["perp"]
	case "Recurring":
		if f["class"] != "priceBinary" && f["class"] != "priceBucket" {
			return nil
		}
		symbol = f["underlying"]
		if f["class"] == "priceBinary" {
			target = f["targetPrice"]
		}
	default:
		return nil
	}
	if assetIDs[symbol] == "" {
		return nil
	}
	if target != "" {
		d, e := hip4.ParseDecimal(target)
		if e != nil || len(target) > 128 {
			return nil
		}
		if cmp, e := d.Cmp("0"); e != nil || cmp <= 0 {
			return nil
		}
	}
	return &referenceAsset{symbol, target}
}

type assetQuote struct {
	Price      string    `json:"price"`
	Cap        string    `json:"marketCap,omitempty"`
	Volume     string    `json:"volume24h,omitempty"`
	Change     string    `json:"change24h,omitempty"`
	Source     time.Time `json:"sourceAt"`
	FreshUntil time.Time `json:"freshUntil"`
	State      string    `json:"state"`
}
type assetPoint struct {
	At    time.Time `json:"at"`
	Price string    `json:"price"`
}
type assetSnapshot struct {
	Provider   string                `json:"provider"`
	Currency   string                `json:"currency"`
	State      string                `json:"state"`
	Observed   *time.Time            `json:"observedAt,omitempty"`
	Quotes     map[string]assetQuote `json:"quotes,omitempty"`
	Symbol     string                `json:"symbol,omitempty"`
	Points     []assetPoint          `json:"points,omitempty"`
	FreshUntil *time.Time            `json:"freshUntil,omitempty"`
}

type geckoClient struct {
	http      *http.Client
	authorize func(*http.Request)
	cache     *readCache
	budget    *rate.Limiter
	mu        sync.Mutex
	pause     time.Time
}

func newGecko(key string) *geckoClient {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	return &geckoClient{
		http:      &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		authorize: func(r *http.Request) { r.Header.Set("x-cg-demo-api-key", key) },
		cache:     newReadCache(),
		// One process, all networks and endpoints: at most 8,933 attempts in 31 days.
		budget: rate.NewLimiter(rate.Every(5*time.Minute), 5),
	}
}

func (c *geckoClient) fetch(ctx context.Context, symbol, days string) []byte {
	path := "/simple/price"
	q := url.Values{"vs_currencies": {"usd"}, "ids": {"bitcoin,ethereum,hyperliquid,solana"}, "include_market_cap": {"true"}, "include_24hr_vol": {"true"}, "include_24hr_change": {"true"}, "include_last_updated_at": {"true"}, "precision": {"full"}}
	if symbol != "" {
		id, ok := assetIDs[symbol]
		if !ok {
			return nil
		}
		path = "/coins/" + id + "/market_chart"
		q = url.Values{"vs_currency": {"usd"}, "days": {"7"}, "precision": {"full"}}
		if days != "" {
			if geckoStep(days) == 0 {
				return nil
			}
			path = "/coins/" + id + "/ohlc"
			q = url.Values{"vs_currency": {"usd"}, "days": {days}}
		}
	}
	c.mu.Lock()
	allowed := time.Now().After(c.pause) && c.budget.Allow()
	c.mu.Unlock()
	if !allowed {
		return nil
	}
	req, e := http.NewRequestWithContext(ctx, "GET", "https://api.coingecko.com/api/v3"+path+"?"+q.Encode(), nil)
	if e != nil {
		return nil
	}
	c.authorize(req)
	resp, e := c.http.Do(req)
	if e != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		if resp.StatusCode == 429 || resp.StatusCode == 401 || resp.StatusCode == 403 {
			c.mu.Lock()
			c.pause = time.Now().Add(10 * time.Minute)
			c.mu.Unlock()
		}
		return nil
	}
	const max = 512 << 10
	b, e := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if e != nil || len(b) > max || !elysium.ValidJSON(b, 8192) {
		return nil
	}
	return b
}

// Convert JSON number tokens directly to bounded fixed-point strings.
func assetDecimal(raw json.RawMessage, signed bool) string {
	if len(raw) == 0 || len(raw) > 80 || raw[0] == '"' {
		return ""
	}
	s := string(raw)
	base, exp, has := strings.Cut(strings.ToLower(s), "e")
	scale := 0
	if has {
		e, err := strconv.Atoi(exp)
		if err != nil || e > 40 || e < -40 {
			return ""
		}
		scale = -e
	}
	if _, frac, ok := strings.Cut(base, "."); ok {
		scale += len(frac)
	}
	n, ok := new(big.Rat).SetString(s)
	if !ok || (!signed && n.Sign() < 0) {
		return ""
	}
	return n.FloatString(max(0, scale))
}

func parseAssets(b []byte, symbol string, now time.Time) assetSnapshot {
	result := assetSnapshot{Provider: "coingecko", Currency: "USD", Symbol: symbol, State: "unavailable"}
	if symbol != "" {
		var data struct{ Prices [][]json.RawMessage }
		if json.Unmarshal(b, &data) != nil || len(data.Prices) < 2 || len(data.Prices) > 200 {
			return result
		}
		var points []assetPoint
		var last time.Time
		for _, pair := range data.Prices {
			var ms int64
			if len(pair) != 2 || json.Unmarshal(pair[0], &ms) != nil {
				return result
			}
			at := time.UnixMilli(ms).UTC()
			price := assetDecimal(pair[1], false)
			if !at.After(last) || at.Before(now.Add(-8*24*time.Hour)) || at.After(now.Add(time.Minute)) || price == "" || strings.Trim(price, "0.") == "" {
				return result
			}
			points = append(points, assetPoint{at, price})
			last = at
		}
		until := last.Add(3 * time.Hour)
		result.Points, result.FreshUntil = points, &until
	} else {
		var data map[string]struct {
			Price     json.RawMessage `json:"usd"`
			Cap       json.RawMessage `json:"usd_market_cap"`
			Volume    json.RawMessage `json:"usd_24h_vol"`
			Change    json.RawMessage `json:"usd_24h_change"`
			Timestamp json.RawMessage `json:"last_updated_at"`
		}
		if json.Unmarshal(b, &data) != nil {
			return result
		}
		for ticker, id := range assetIDs {
			v := data[id]
			var sec int64
			price := assetDecimal(v.Price, false)
			if json.Unmarshal(v.Timestamp, &sec) != nil || sec < now.Unix()-86400 || sec > now.Unix()+60 || strings.Trim(price, "0.") == "" {
				continue
			}
			if result.Quotes == nil {
				result.Quotes = map[string]assetQuote{}
			}
			at := time.Unix(sec, 0).UTC()
			result.Quotes[ticker] = assetQuote{price, assetDecimal(v.Cap, false), assetDecimal(v.Volume, false), assetDecimal(v.Change, true), at, at.Add(15 * time.Minute), "fresh"}
		}
		if result.Quotes == nil {
			return result
		}
	}
	result.Observed = &now
	result.State = "fresh"
	return result
}

func (c *geckoClient) serve(root context.Context, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	symbol := strings.TrimPrefix(r.URL.Path, "/api/underlyings")
	if parts := strings.Split(symbol, "/"); len(parts) == 4 && parts[2] == "ohlc" {
		c.ohlc(root, w, r, parts[1], parts[3])
		return
	}
	ttl := 10 * time.Minute
	if symbol != "" {
		if !strings.HasPrefix(symbol, "/") || assetIDs[symbol[1:]] == "" {
			apiError(w, 404, "Unknown asset")
			return
		}
		symbol = symbol[1:]
		ttl = time.Hour
	}
	now := time.Now().UTC()
	out := parseAssets(nil, symbol, now)
	if c != nil {
		value, _, ok := c.cache.get(r.Context(), root, symbol, ttl, func(ctx context.Context) cachedRead {
			raw := c.fetch(ctx, symbol, "")
			snapshot := parseAssets(raw, symbol, time.Now().UTC())
			if snapshot.Observed == nil {
				return cachedRead{}
			}
			body, _ := json.Marshal(snapshot)
			return cachedRead{code: 200, body: body}
		})
		if ok && value.code == 200 {
			json.Unmarshal(value.body, &out)
			now = time.Now().UTC()
			out.State = "stale"
			if out.FreshUntil != nil && now.Before(*out.FreshUntil) {
				out.State = "fresh"
			}
			for k, q := range out.Quotes {
				if now.Before(q.FreshUntil) {
					out.State = "fresh"
				} else {
					q.State = "stale"
					out.Quotes[k] = q
				}
			}
		}
	}
	json.NewEncoder(w).Encode(out)
}
