# Track D — real-time market data

Kataret's market-detail page now receives automatic HIP-4 order-book updates through the shared public SDK, Go SSE and the existing Next application proxy. Prices and financial values retain exact decimal text. The design, branding, offline drafts and financial authorization controls are retained.

## Run locally

```sh
cd /private/tmp/elysium-abc-integration
./scripts/start-local.sh upstream
```

Open http://127.0.0.1:3000; the backend is http://127.0.0.1:8080. Select Testnet and a market with an available native book. Mainnet is also supported for public reads. A quiet, empty or one-sided market may have no midpoint or implied probability. Source observations and actual price movement are different claims.

Use `./scripts/start-local.sh fixture` for historical acceptance testing. Stop the script with Ctrl+C before switching modes. It checks both ports, owns only its own child processes, disables npm lifecycle scripts and builds both applications. It never kills existing listeners. Logs live in ignored `.local/`. No approval file is supplied by either command; public financial execution remains disabled.

## Scope and architecture

Starting checkout: `/private/tmp/elysium-abc-integration`, branch `track-d/realtime-market-data`, clean at `7e19fee` (the public streaming SDK checkpoint after `f66edb6`). D.4.1 was absent. Existing worktrees and ancestry were preserved. A subsequent fetch found no newer remote Track D commit; main advanced independently and was not integrated or changed.

```
Hyperliquid public WebSocket
  → one shared MarketStream per backend process
  → one lazy dynamic physical session per network
  → generation-fenced, bounded snapshot store
  → bounded Go SSE subscribers
  → existing same-origin Next rewrite
  → market-detail EventSource and exact display
```

Elysium-first provider selection is retained. No equivalent verified Elysium HIP-4 streaming source exists in the repository's accepted evidence, so this implementation uses the Hyperliquid public-read fallback. It does not claim deployed Elysium market-data or execution support.

## Completed milestones

| Milestone | Implemented behavior | Verification |
| --- | --- | --- |
| D.4.1 | A globally increasing generation on each zero-to-one interest transition; shared references keep it; exhaustion fails closed; no historical key map | Lifecycle, overflow, capacity churn and repeated race tests |
| D.4.2 | Generation attached to physical pending/active/unsubscribing entries; retired coins cannot be reused on the same connection | Phase matrix, delayed ACK/book and real loopback WebSocket reconnect tests |
| D.4.3 | Reconcile compares key and generation; unrelated ordinary additions/removals remain on the existing connection | Existing reconcile/dynamic tests, explicit reuse reconnect assertion |
| D.4.4 | Publication and final-release invalidation serialized under registry ownership; defensive exact snapshots; ordering/conflict/replay rules retained | Concurrent release/publication, freshness, conflict and replay tests |
| D.4.5 | Final release deletes entry and reclaims bytes; admitted interests fit configured entry capacity; memory pressure remains bounded | 500 distinct-market churn cycles at capacity one, byte assertions and existing storage tests |
| D.4.6 | Lifecycle, stale callback, cleanup, permits, rollover, recovery, bounded state and concurrency coverage | Full Go/race suites, repeated focused race runs, live opt-in reads |
| 1.12.6E | SDK formatting, documentation, tests, race, vet, dependency and vulnerability checks | SDK checkpoint and final checks |
| 1.13 | Shared backend SSE, admission, immediate cached observation, deadlines, shutdown and truthful states | Real HTTP incremental delivery, fixture, validation, stale/failure, stalled writer and cleanup tests |
| 1.14 | Live detail metrics, indicative probability, book/depth/spread, age and status; lifecycle fencing and snapshot fallback | TypeScript, production build, existing browser suites, new contract/lifecycle tests |
| 1.15 | Controlled Go → Next → browser changes, two tabs, switching, quiet-book staleness and public read-only observations | Screenshots and recorded results under `experiments/track-d` |

## SDK lifecycle and locking

Lock order for atomic interest ownership is registry → snapshot store → notifier. Notification work is bounded, nonblocking channel sends; no callbacks run under these locks. Subscription ownership and stream shutdown retain their separate lock order; shutdown snapshots owned subscriptions before closing them.

Final reference release invalidates the snapshot before another acquisition can create a new interest generation. A stale callback cannot publish or satisfy `Latest()` for that new generation. Shared references preserve the existing book. Interest generations never wrap.

The upstream protocol does not echo our generation in acknowledgements. We cannot attribute every delayed ACK to an upstream lifecycle solely from its contents. Same-coin reuse on an ambiguous physical connection therefore closes that connection. A bounded per-session retired-coin map is discarded on connection closure; reaching its bound also recycles. Delayed retired-coin books are discarded. Unrelated interests reconnect only when safe reuse or the bounded history limit requires a physical recycle.

Healthy lifecycle recycling is paced at least six seconds apart, without consuming the separate finite transport-failure retry allowance. The existing process-shared admission still controls all attempts, subscriptions and messages. Transport retry exhaustion and terminal protocol failures remain visible failures. Consumer cancellation interrupts waiting and closes physical resources. Last-network-interest removal returns the worker to lazy waiting.

## SSE contract and operating bounds

`GET /api/markets/{canonicalOutcome}/book/{0|1}/stream?network=mainnet|testnet`

Same-origin clients receive `event: market` JSON containing:

| Field | Meaning |
| --- | --- |
| `network`, `outcome`, `side`, `encoding`, `coin` | Explicit identity; IDs/encoding remain decimal strings |
| `state`, `connected`, `fresh` | Connection and freshness signals, independent of worker-running state |
| `connectionGeneration`, `interestGeneration` | Latest attempted physical session and logical consumer-interest lifecycle, as strings |
| `receivedAt` | First receipt of the accepted observation, UTC RFC3339, or null |
| `mode`, `provenance` | Upstream vs historical; provider, observation kind and exact source timestamp |
| `data` | Null or exact `coin`, `time`, levels, best prices, midpoint/spreads, both-side depth/notional and book shape |

States are `connecting`, `connected` (no accepted book yet), `live`, `reconnecting`, `stale`, `unavailable` and `failed`. Fixture mode emits a historical/unavailable event and closes; it never opens an upstream socket. A fresh observation is indicative market data, not an executable price guarantee. Book shape is empty, one-sided, two-sided or crossed. Crossed spreads retain their sign; the UI suppresses their implied probability.

There are at most 16 SSE consumers, within the unchanged 32-request admission boundary; remaining ordinary request capacity is preserved. Existing ingress limits, path/query/network validation, cache contracts and native financial-route checks remain. SDK notifications coalesce to capacity one. Writes have five-second deadlines, refresh per send, and flush immediately. One-second typed heartbeat/state events keep quiet streams active and re-evaluate freshness. Slow writers release both subscriber references and client admission. Root cancellation drains streams before server shutdown. No global HTTP timeout was removed or extended.

The existing Next rewrite streams incrementally without an extra proxy route. A browser test kept it open over 35 seconds and verified independent event delivery. In deployment, keep this path same-origin, disable proxy/CDN buffering and caching, and allow long-lived responses with an idle timeout longer than the heartbeat. Public hosted/CDN behavior was not deployed or verified by this milestone.

## Frontend behavior

A single hook owns EventSource and timers for a network/outcome/side key. Switching identity closes the old source, cancels retries and fences late callbacks. On transport closure it retries three times with 1/2/4-second delays; malformed or terminal server events stop. Initial REST data remains a labeled snapshot. If no stream book is available after failure, REST fallback refreshes every 15 seconds. Accepted stream books take precedence over delayed REST responses; failures retain and label the last stream observation.

Receipt age advances on a local timer even without events. Source and receipt age both gate the live label. Payload identities, timestamps, levels and exact financial text are validated. Client financial strings are bounded to 256 characters and books to 200 levels per side; unsupported payloads fail visibly rather than being coerced. Probability shifts the decimal point with BigInt-backed exact arithmetic; authoritative book metrics are calculated by the Go SDK. No new dependency was added.

## Verification evidence

**Verified locally:** full Go tests and race detector; focused repeated streaming race tests; Go build/vet, module integrity, gofmt/diff checks and public SDK documentation checker. `govulncheck` v1.11.0 reported no vulnerabilities; npm installation audit reported zero vulnerabilities. Registry validation and Python regression tests passed. All eight pinned official-reference signing vectors regenerated offline and matched byte for byte.

**Verified locally:** strict TypeScript and production webpack build; all existing integration, capability, native preparation, wallet, exact order, testnet mock, interactions, responsive browser and accessibility suites. Responsive checks covered 24 primary-page views at six widths with no page errors or page overflow. Axe reported zero violations on landing, markets, detail, portfolio, protocol status and testnet trading. The repository has no separate ESLint script; formatting and TypeScript were run without adding a lint migration.

**Verified controlled browser behavior:** bid `0.40` → `0.50`, midpoint/probability `0.5`/`50%` → `0.55`/`55%`, exact quantity `9007199254740993`, spread/depth changes without refresh, side/network changes, second-tab closure, reconnecting presentation, quiet-book staleness and a long-lived real Next proxy response. The test publisher exists only in `_test.go`; it cannot be enabled in the application binary.

[Before](../../experiments/track-d/browser/controlled-before.png), [after](../../experiments/track-d/browser/controlled-after.png), [stale](../../experiments/track-d/browser/controlled-stale.png), [machine-readable result](../../experiments/track-d/browser/controlled-result.json). These screenshots show controlled test data, not real market movement.

**Verified public read-only SDK behavior:** real testnet `#110740` and `#110741` observations, shared multiplexing and dynamic subscription/recycle recovery. Observed one-sided prices were bid `0.53` and ask `0.47`, quantity `82.0`. Multiple source timestamps arrived; these observed prices did not change. No signatures, agent registrations, funding or exchange submissions occurred.

**Verified real-feed browser behavior:** testnet outcome `11074`, side 0, coin `#110740` rendered real fresh observations without refresh. Two browser tabs shared logical and physical generation identity; the remaining tab received a newly observed source timestamp after the other closed. No page errors or financial API writes occurred. The bid stayed `0.53`, with no ask; no actual price movement was observed. [Desktop](../../experiments/track-d/browser/live-testnet-desktop.png), [mobile](../../experiments/track-d/browser/live-testnet-mobile.png), [observations](../../experiments/track-d/browser/live-result.json).

**Reported context:** earlier integration and Elysium capability conclusions are retained from the accepted ADR and reports; this milestone did not independently establish new Elysium HIP-4 capabilities.

**Unverified/out of scope:** public deployment/CDN behavior, actual market price movement during the sampled real-feed window, market liquidity/executability, Elysium HIP-4 streaming support and financial execution authorization. Mainnet financial execution, public financial execution and testnet approval requirements are unchanged. This milestone does not create charts, market simulation in production or trading approval.

## Reproduce verification

Run `go test ./...`, `go test -race ./...`, `go vet ./...`, `go build ./...`, `go mod verify`, `go run ./tools/check-sdk-docs`, and the existing registry/vector/security checks. With the fixture app running, run every `verify:*` frontend script, including `npm run verify:stream`.

For the actual Go-SSE-to-built-Next browser regression, build the frontend with `OUTCOMES_API_URL=http://127.0.0.1:8080`, start only that built frontend on port 3000, leave API port 8080 free, then run:

```sh
HIP4_SSE_BROWSER=1 go test ./cmd/outcomes-api -run '^TestMarketSSEBrowserHarness$' -count=1 -timeout 120s -v
```

The test owns its API listener and refuses a conflict. It requires Chrome. Opt-in public reads: `HIP4_LIVE_STREAM=1 go test ./sdk/hip4 -run 'TestLiveStreamOrderBook|TestLiveStreamMultiplex|TestStreamDynamicLive' -count=1 -timeout 120s -v`. Browser-only public verification is also available with `HIP4_LIVE_STREAM=1 node frontend/realtime-live.mjs` from the repository root (set `ARTIFACT_DIR` explicitly when choosing an output location). Default tests use no external market requests. CI now runs on `track-d/**` pushes and has a dedicated controlled streaming browser job alongside all inherited checks.

## Checkpoints

- `d34290e`: SDK interest generations, atomic invalidation, connection health and cleanup.
- `70a49cf`: shared bounded SSE backend and contract tests.
- `87f3e21`: paced healthy SDK recycling and public SDK documentation.
- `1e112e0`: immediate cached SSE state, UTC receipts and owned shutdown.
- `3dde104`: exact live frontend, bounded browser retries, strict event validation and browser regressions.
- `74af1f6`: strict retired-history cap under acknowledgement bursts.
- Final verification/documentation follows these commits. Hosted CI and the final branch SHA are reported with delivery; no main merge or deployment is part of this change.
