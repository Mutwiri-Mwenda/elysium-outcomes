# Track N · CoinGecko underlying assets

Set `COINGECKO_API_KEY` in the upstream Go server environment only. Missing credentials, fixture mode and failed reads produce an unavailable state. The browser calls the application API. The server sends the [Demo header](https://docs.coingecko.com/v3.0.1/reference/authentication) only to `https://api.coingecko.com/api/v3`, refuses redirects and discards upstream errors. Requests have a five-second timeout and 512 KiB response cap.

| Application GET | CoinGecko data | Cache | Freshness from source |
|---|---|---|---|
| `/api/underlyings` | [Batched USD quotes](https://docs.coingecko.com/reference/simple-price), market cap, 24h asset volume and change | 10 min | 15 min |
| `/api/underlyings/{symbol}` | [Seven-day USD history](https://docs.coingecko.com/reference/coins-id-market-chart) on demand | 1 hour | 3 hours from last point |

The process shares cache entries, in-flight reads and one rate limiter across both HIP-4 networks. Burst five and one refill per five minutes allow up to 8,933 attempts in 31 uninterrupted days. Restarts, other processes and other key users require shared quota planning. HTTP 401, 403 and 429 pause new requests for ten minutes.

[CoinGecko Demo](https://www.coingecko.com/en/api) lists 100 calls/minute and 10,000 calls/month. Display the linked credit [Data provided by CoinGecko](https://www.coingecko.com/en/api) alongside the data. [Demo excludes commercial use](https://support.coingecko.com/articles/1043089972-what-are-the-differences-between-commercial-and-custom-licenses). Confirm licensing before commercial use or redistribution.

Only BTC/bitcoin, ETH/ethereum, HYPE/hyperliquid and SOL/solana are mapped. Supported templates use exact perp or recurring underlying fields. Binary price, price touch and recurring binary definitions supply single thresholds. Scalar and bucket definitions supply context only. Unknown symbols and templates remain unmapped.

Source times use Unix seconds for quotes and milliseconds for charts. Future skew beyond one minute, quotes older than one day and out-of-order chart points are rejected. Cache hits retain original observation times. Only fresh prices support comparisons. Distance is the absolute USD difference. Direction comes from threshold minus spot. Required movement divides that signed difference by spot and multiplies by 100, using exact rationals with half-even rounding to eight decimal places for display. These comparisons do not drive HIP-4 odds, venue reference prices, execution or settlement. Onchain analytics remain deferred after the reported 401.

Run `go test -race ./cmd/outcomes-api -run TestGecko` and, against the fixture application, `npm run verify:underlyings` from frontend. Both use mock data.

## Market Pulse charts

The following matrix applies separately to each explicit asset pair. These feeds are independent of the selected HIP-4 network. Neither determines outcome probabilities, settlement prices or prediction market volume.

| Card | CoinGecko USD ID | Hyperliquid mainnet perpetual |
|---|---|---|
| BTC | bitcoin | BTC |
| ETH | ethereum | ETH |
| HYPE | hyperliquid | HYPE |
| SOL | solana | SOL |

Every interval supports the listed inclusive range presets between its minimum and maximum. The presets are 1H, 6H, 12H, 1D, 7D, 15D, 30D, 90D and 1Y. A preset requests a time window. Asset listing dates, provider retention and gaps can reduce the result. ALL and 1s, 5s, 10s, 15s and 30s remain disabled on both providers.

| Source | Display interval | Input | Presets |
|---|---|---|---|
| CoinGecko | 30m, 1h | Native 30m, pairs for 1h | 1H–1D |
| CoinGecko | 6h | Twelve 30m | 6H–1D |
| CoinGecko | 4h | Native | 6H–30D |
| CoinGecko | 12h | Three 4h | 12H–30D |
| CoinGecko | 1D | Six 4h | 1D–30D |
| Hyperliquid | 1m | Native | 1H–1D |
| Hyperliquid | 5m, 10m | Native 5m, pairs for 10m | 1H–15D |
| Hyperliquid | 15m | Native | 1H–30D |
| Hyperliquid | 30m, 1h | Native | 1H–90D |
| Hyperliquid | 4h | Native | 6H–1Y |
| Hyperliquid | 6h | Six 1h | 6H–90D |
| Hyperliquid | 12h | Native | 12H–1Y |
| Hyperliquid | 1D | Native | 1D–1Y |

### Provider evidence and limits

On 2026-12-19 public [CoinGecko OHLC](https://docs.coingecko.com/v3.0.1/reference/coins-id-ohlc) reads for each ID returned 48 half-hour bars (1 day), 42 four-hour bars (7 days), and 180 four-hour bars (30 days). Timestamps denote close. The API returns UTC opening times after subtracting the native step. The 15D view slices the 30-day feed. Longer Demo windows use four-day candles and Demo history is limited to 365 days. [WebSockets](https://www.coingecko.com/en/api/websocket) require a paid plan. No paid feed or custom interval is used.

`GET /api/underlyings/{symbol}/ohlc/{1|7|30}` shares the original budget and coalescing cache. TTL is half a native interval. A cold load can spend the burst on quotes and four sparklines. Additional uncached windows can be unavailable until refill. Quote timestamps and chart timestamps are independent. Sparklines use seven-day OHLC closes only. The original sampled market chart endpoint remains independent.

[Hyperliquid REST](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint#candle-snapshot) returned 4h history for all four assets. [WebSocket candle subscriptions](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/websocket/subscriptions) returned all 32 native asset and interval pairs. The native interval codes are 1m, 5m, 15m, 30m, 1h, 4h, 12h and 1d. The BTC adapter check returned 1,000 REST rows and a current socket bar.

`GET /api/underlyings/{symbol}/perp/{interval}/{0..4|live}` admits five 1,000-bar pages with ten-bar overlap within the 5,000-candle retention limit. The UI merges by opening timestamp, prioritizing newer pages. Each load reserves 105 units from the existing shared HTTP budget. The live endpoint reads one bounded, multiplexed WebSocket cache. The browser polls every three seconds while open. Socket inactivity times out at 30 seconds, reconnect waits 15 seconds and idle consumers release the feed after approximately one minute. The current native bucket may change. Grouped views require complete contiguous UTC buckets. Missing bars remain gaps. Price, cap and volume calculations retain exact strings until formatting. Only the plot uses floating-point coordinates.

### Attribution and checks

[TradingView Lightweight Charts](https://tradingview.github.io/lightweight-charts/docs#license-and-attribution) 5.4.0 is Apache-2.0. The chart retains its TradingView link and visible creator credit. The [license](../../frontend/public/assets/tradingview-LICENSE.txt) and [notice](../../frontend/public/assets/tradingview-NOTICE.txt) ship alongside unmodified asset icons from CoinGecko's [Bitcoin](https://coin-images.coingecko.com/coins/images/1/small/bitcoin.png), [Ethereum](https://coin-images.coingecko.com/coins/images/279/small/ethereum.png), [Hyperliquid](https://coin-images.coingecko.com/coins/images/50882/small/hyperliquid.jpg) and [Solana](https://coin-images.coingecko.com/coins/images/4128/small/solana.png) listings. Asset marks remain with their owners.

Run `go test -race ./sdk/hip4 ./cmd/outcomes-api`, then `npm run verify:terminal` and `npm run verify:underlyings` against fixtures. The optional `PULSE_LIVE=1 go test ./cmd/outcomes-api -run TestPulseLive -count=1` checks public BTC mainnet reads.
