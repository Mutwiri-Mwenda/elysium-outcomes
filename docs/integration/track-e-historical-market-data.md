# Track E — historical market data and interactive charts

Worktree `/private/tmp/kataret-track-ef`, branch `track-ef/historical-charts-trading-terminal`, based on verified Track D `c8355d5`. Track D, main and production worktrees remain separate. This milestone adds public reads and recorded quotes; no financial authorization is changed.

## Sources and evidence

**Verified:** a bounded native `candleSnapshot` probe for currently listed mainnet outcome 67577 (`#675770`) returned OHLC 0.081/0.141/0.141/0.081, base volume 68.0 and five reported trades in one 1h bucket. **Verified:** testnet `#110740` returned an empty array for the sampled window; an older mainnet `#629580` sample returned 500/null. These observations establish market/window-specific behavior, not universal support or complete historical coverage. Raw responses and requests are under `experiments/track-ef`.

**Reported:** official information API documents latest 5,000 candles, millisecond bucket opening/closing times, OHLC strings and base volume. Official rate limits specify base 20 plus response-dependent candle cost per 60 returned records. The official Python SDK forwards candle requests. See [research and authoritative links](../research/hip4-historical-data.md).

**Unverified:** equivalent Elysium-native HIP-4 history, universal native HIP-4 coverage, complete archive pagination, market creation timestamps and general authoritative resolution deadlines. No contract addresses, candle support or dates are invented. Existing `recentTrades` restrictions remain in place; quote activity is not a trade tape.

Source preference is available native Hyperliquid candles after unverified Elysium support, then Kataret-recorded verified public quotes. Native traded prices and recorded midpoints are separate series. Historical fixtures and controlled test data are explicitly identified.

## SDK and resource admission

`Client.OutcomeCandles(ctx, encoding, interval, start, end)` accepts canonical outcome encodings, supported bounded intervals and a maximum 30-day window. It validates required fields, exact prices/volume/counts, OHLC envelope, identity, interval, chronology and the 5,000-row source cap. The application returns at most 2,048 native bars. Invalid/null/mismatched responses fail visibly.

Every physical attempt, including retries and failed/interrupted attempts, reserves **105 units before dispatch**: 20 + ceiling(5000/60) + one boundary unit. Generic fixed-weight candle access remains rejected. Default SDK burst 40 remains unchanged and fails closed for this operation.

The application explicitly supplies ONE limiter to both public clients and the existing native read client: **880 sustained + 120 burst = 1000**, preserving the original 960 + 40 aggregate allowance. Queue/concurrency/cooldown constraints remain. No independent candle budget is created. Native success, empty and unavailable results use the inherited bounded read cache: 64 entries, 8 MiB, eight flights, 12-second worker budget and 60-second history TTL. There is no automatic archive pagination.

The authoritative review also corrected existing `userRole` admission from 20 to its documented 60 units. Default SDK callers must explicitly rebalance their shared limiter to admit it. Retry accounting has regression coverage; this strengthens read safety and does not alter execution gates.

## Recorded quote collection and durability

Collection uses the existing selected-market SSE subscription and shared MarketStream. It creates no extra WebSocket connection and does not subscribe to every market. Only actually received fresh observations matching network, encoding, coin and physical generation are eligible. The live event is flushed before durable recording so local disk latency does not delay its initial delivery.

Policy:

- At most **32 network/encoding series**, sampled at most once per **five receipt seconds**.
- At most **2,048 original observations per series**, **1 MiB per file**, **32 MiB owned JSON**, plus at most one atomic rewrite temporary file.
- Retention ceiling **30 days**, enforced on startup/read/write. Point and byte caps can shorten actual coverage substantially (continuous 5s sampling reaches 2,048 points in about 2h50m). Long native history is preferred where available; this is not a promise of 30 days of recorded ticks.
- New series stop recording at capacity; existing live feeds continue. Retired data is removed on subsequent access/startup, and no synthetic backfill is created.
- Private POSIX directory `.local/market-history` by default (`-history-dir` override). A nonblocking exclusive directory lock prevents concurrent process ownership.
- Private temporary write, file sync, atomic rename, directory sync, then memory publication. Startup cleans orphan rewrite files and validates bounded persisted records. Corruption fails closed with a startup error, rather than silently inventing or replacing history.
- Identical source replays do not refresh receipt time or duplicate history. Conflicting/older timestamps are rejected. Queries return defensive copies; shutdown waits for active writes before releasing ownership.

Recorded points retain network, encoding, coin, source/receipt timestamps, best bid/ask, midpoint/spread where valid, both-side quantity depth and book shape. Empty/one-sided/crossed observations never acquire a fabricated midpoint. No quote record contains inferred traded volume.

## HTTP contract

`GET /api/markets/{id}/book/{0|1}/history?network=mainnet|testnet&range=1h`

Windows: `15m`, `1h`, `4h`, `1d`, `7d`, `30d`, `all` (all retained within the 30-day policy). Optional canonical millisecond `start`/`end` and `interval` 5000/60000/300000/3600000/86400000 are bounded. The query limit is 192 characters on this route only; inherited ordinary request limits remain unchanged. Unsupported keys, duplicate values, malformed identities, future/oversized windows and unsupported intervals return 400. GET-only ingress and admission remain inherited.

The response binds `network`, `outcome`, `side`, `encoding`, `coin`; contains exact `points`, their recording `kind`, selected `range`/`interval`, `status` empty/partial, explicit `partial`, coverage and recording-error information. `native` independently contains status, nullable retrieval time and exact native OHLC/volume/count strings. `preferredSource` chooses the available source. `coverageBasis` distinguishes quote source time from native bar opening time; recorded coverage remains separately available. The response is capped at 2 MiB and sent no-store. No raw upstream errors are exposed.

Recorded query aggregation selects the last actual source observation in each requested interval; it creates no synthetic timestamps, zeros, OHLC or interpolation. Missing buckets are omitted. Native bar timestamps describe aggregation buckets, not individual execution times or market creation. Unavailable history is explicit; an empty native response is not proof that no trades ever happened.

## Browser integration

Dependency-free responsive SVG charts use actual container dimensions, a 0–100% axis, source timestamps, pointer crosshair/readout, keyboard/touch range control and all requested windows. Native traded prices and quote midpoints have separate selectors and provenance. Fresh quote updates are a distinct overlay in native mode and never rewrite traded OHLC or trade volume.

REST history and the existing detail-page SSE merge by source timestamp; live values win equal timestamps, older arrivals cannot replace a later interval value, and client memory is capped at 2,048 points. Current quote intervals retain the last observed source timestamp. Identity changes remount/fence state, while ordinary updates preserve selection. Significant gaps (over max(30s, 3×quote interval), or 3×native interval) break lines; discrete observations remain visible. One-sided/crossed points break quote paths. Partial coverage is labelled, including all-retained views. Related metadata question outcomes can be compared independently when matching histories exist; no complementary probability or mutual exclusivity is inferred.

## Verification and delivery

Checkpoints: `2d9beab` research, `2ddaa78` recorded history/API, `1eb0874` native candles and admission, `55a40b0` charts. Tests, final screenshots, local startup and hosted CI status are reported in [Track F delivery](track-f-trading-terminal.md) and the final delivery message. Results are claimed only after actual execution.

Production requirements: one POSIX history owner per directory, reliable local storage/backup and disk monitoring, coordinated egress across processes/replicas, and verified same-origin streaming proxy/CDN settings. Public deployment/CDN behavior is unverified. Automated/local checks alone do not establish production readiness.

Final public application verification additionally rendered **166 native 1h candles** for currently listed mainnet outcome 53892. The earlier 67577 probe subsequently became unavailable, demonstrating the need for market/window-specific fallback. See the [actual native response](../../experiments/track-ef/live-browser/native-history-response.json), [browser result](../../experiments/track-ef/live-browser/native-history-results.json) and [executed results in Track F](track-f-trading-terminal.md#executed-evidence--18-december-2026). Controlled screenshots are explicitly identified separately from public observations. Acceptance/lifecycle checkpoint: `dd9605f`.
