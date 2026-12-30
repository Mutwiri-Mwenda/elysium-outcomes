# HIP-4 historical data research — 18 December 2026

Verified research baseline: Track D `c8355d5`; exact shared streams remain the canonical public quote source.

| Candidate | Evidence and classification | Decision |
| --- | --- | --- |
| Elysium history | Unverified: accepted ADR 0002 has no verified HIP-4 historical reader/address/ABI. The documentation origin was inaccessible during this review. | No invented integration. |
| Hyperliquid candleSnapshot | Reported: official information API documents latest 5,000 candles, intervals 1m through 1M, t/T start/end milliseconds, OHLC strings and actual volume. The official Python SDK forwards this request. Documentation describes spot/perpetuals and does not establish HIP-4 coverage. | Do not assume outcome compatibility. |
| Native HIP-4 candles | Verified bounded probes: testnet #110740 returned HTTP 200 and []; mainnet #629580 returned HTTP 500/null for the last 24h, 1h intervals. A further current outcomeMeta identity, mainnet #675770, returned one populated 1h candle (o 0.081, c/h 0.141, l 0.081, v 68.0, n 5). Native HIP-4 candle support is Verified for that identity/window, not all markets/networks. | Prefer available native candles; keep quote fallback and separate the two price series. |
| recentTrades | Reported weight 20 plus response-dependent surcharge per 20 returned items; existing audited restrictions lack a guaranteed maximum/cost contract. Offline fixtures establish schema only. | Keep live recentTrades disabled. Quote updates are not trades. |
| Historical books | Unverified native archive endpoint. l2Book provides a snapshot, not an archive. | Record actually received fresh Track D observations only. |
| Volume/open interest | No verified HIP-4 mapping/complete source established here. | Unavailable; never infer from resting depth. |
| Creation/deadline | Metadata descriptions can contain template time text; no general creation-time or authoritative lifecycle field verified. Existing settledOutcome provides HTTP-reported settlement fractions. | Retain raw rules; parsed template deadlines are explicitly reported, expiry is not settlement. |
| Kataret recorded quotes | Verified by implementation/tests: same shared stream, source/receipt identity, exact prices/depth; no extra upstream subscription for charts. | Preferred available fallback; history begins at actual collection. |

Each probe conservatively accounts for 104 weight units (20 base + ceiling(5000/60)), uses at most a 2 MiB response and a 15s timeout, with no automatic pagination/retry. Probe artifacts are under experiments/track-ef. The response-dependent rounding and global HIP-4 native completeness remain unverified; ordinary fixed-weight SDK admission is unchanged.

Sources: [official information API](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint), [official limits](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/rate-limits-and-user-limits), [official Python implementation](https://github.com/hyperliquid-dex/hyperliquid-python-sdk/blob/master/hyperliquid/info.py), existing ADR 0002 and hip4-recent-trades.md. Third-party candle claims are not accepted as proof of native compatibility. No live trade endpoint is enabled.


## Reviewed native implementation

The specific SDK candle reader reserves 105 units before every attempt (20 + ceiling(5000/60) + one boundary unit). The generic dynamic read path stays blocked. Application clients share one limiter rebalanced to 880 sustained + 120 burst, preserving the original aggregate 1000-unit allowance (960 + 40); queue/concurrency/cooldown protections remain. The same limiter is supplied to both public networks and the existing native read client. SDK defaults remain unchanged. Native results and failures are cached for 60 seconds with bounded entries/flights; the browser receives at most 2048 chronological bars and explicit partial coverage. No automatic archive pagination occurs.

Review also found the existing userRole read assigned 20 units despite the official table specifying 60. It is corrected to 60 with retry-admission regression coverage. This strengthens read admission and does not change financial authorization. The default 40-unit SDK burst now rejects that operation until a shared limiter is explicitly rebalanced.
