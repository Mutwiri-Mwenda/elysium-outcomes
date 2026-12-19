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
