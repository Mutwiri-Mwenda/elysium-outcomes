# Kataret

Kataret is a non-custodial prediction market application for Hyperliquid HIP-4 outcomes. Explore markets, inspect liquidity, prepare an order draft or review a public account. The public service is read-only. Elysium testnet supplies selected native previews when runtime checks pass.

## Run locally

Use Go 1.26.12, Node.js 23.11.0 with npm (the CI versions), Python 3, curl and Bash. From the repository root, leave `PORT` unset and choose two free ports.

```sh
API_PORT=8095 WEB_PORT=3106 ./scripts/start-local.sh fixture
```

Open [Kataret](http://127.0.0.1:3106) and check [API readiness](http://127.0.0.1:8095/readyz). The script installs locked frontend dependencies, builds both services and serves historical captures. Try [market 62958](http://127.0.0.1:3106/markets/62958) or **Explore captured account** in Portfolio. Fixture observations describe the capture time. No wallet or provider key is required.

Stop with Ctrl+C before switching to live public reads.

```sh
API_PORT=8095 WEB_PORT=3106 ./scripts/start-local.sh upstream
```

Upstream mode needs network access. Select mainnet or testnet in the header. The script defaults to ports 8080 and 3000 when overrides are omitted. Keep local history and private session files under `.local/` out of source control.

## Product guide

| Page | What you can check |
| --- | --- |
| [Markets](http://127.0.0.1:3106/markets) | Search by ID, asset or question. Filter by category and lifecycle, group related outcomes and switch between cards and tables. The featured preview shows price history, depth and recent executions where available. |
| Market detail | Choose a side to inspect exact bids, asks, depth, spread, timestamps and settlement evidence. Compare native candles with recorded quotes. Prepare an offline limit draft and inspect estimated notional and depth-based costs before fees. |
| [Intelligence](http://127.0.0.1:3106/markets?view=signals) | Review catalysts, quote activity and signals with original evidence and hypothetical evaluations. Ask Kataret provides deterministic research. Optional AI requires separate configuration and authorization. |
| [Liquidity](http://127.0.0.1:3106/liquidity) | Rank observed books and compare displayed depth, estimated VWAP and slippage for a reference size. Available liquidity can change before execution. |
| [Portfolio](http://127.0.0.1:3106/portfolio) | Enter a public address or select a connected wallet. Inspect balances, open orders, recent fills, exposure, concentration, depth-limited proceeds and payout scenarios. Local session orders are scoped to the connected owner and network. |
| [Protocol status](http://127.0.0.1:3106/protocol-status) | Check operation-level availability, network, evidence and provider routing. The local testnet review flow is closed by default. |

Use **Watch side** on a market to compare up to four sides on Markets.
Thresholds stay in browser storage by network and connected address or guest.
Anyone with access to the browser profile can read them. Alerts require an
open overview and a fresh, consistent two-sided stream. Under **Size &
settlement scenarios**, size whole shares against a buy budget, inspect
hypothetical payouts and preview testnet split or merge amounts offline.

See the [three-minute walkthrough and release gates](docs/product/track-q-demo.md).

### Reading the numbers

- A midpoint is an indicative price. Recorded quotes, executed trades and reported settlements are distinct observations. Check source and age before comparing them. Quote history begins when collection starts. Scanner coverage is bounded and gaps remain visible.
- Portfolio valuation checks up to 24 positive positions. A marked subtotal can be partial. Capital requires complete mark coverage and valid USDC cash. Unheld shares may exceed visible bid depth. P&L requires reconciled fills, fees, inventory and basis. Ambiguous or incomplete records suppress the calculation. [Portfolio and risk](docs/integration/track-p-portfolio-risk.md)
- A reported payout does not prove receipt. A settled outcome with status 3 has no available payout fraction. Wallet connection shares an address and grants no trading permission. Public order submission and cancellation, mainnet execution and EL1Write stay disabled. [Trading readiness](docs/integration/track-k-trading-readiness.md)

## Architecture and data sources

The Next.js and TypeScript frontend in `frontend/` calls same-origin `/api` routes. Next rewrites them to the Go service in `cmd/outcomes-api` using the build-time `OUTCOMES_API_URL`. The server validates requests, limits load and shares upstream subscriptions. Browsers receive snapshots and updates through server-sent events. The HIP-4 SDK preserves decimal strings and large identifiers. Portfolio calculations use exact rational arithmetic.

| Component | Responsibility and limits |
| --- | --- |
| [Hyperliquid SDK](docs/sdk/hip4-interface.md) | Catalogue, questions, outcome books, candles, trades, balances, orders, fills and settlement reports. Outcome ID × 10 + side gives the encoding. Book coins use `#` and account tokens use `+` before the digits. [Streaming](docs/integration/track-d-realtime-market-data.md) |
| [Elysium and routing](docs/integration/track-j-native-el1read.md) | `internal/elysium` and `internal/capabilities` check chain identity, health, pin age and data consistency. Upstream testnet (99801) can preview an individual balance, book or outcome status via EL1Read. Missing evidence falls back to a labeled direct read. The Hyperliquid stream supplies an independent ladder. Mainnet (99901) native HIP-4 and populated native account pages remain gated. |
| [Local storage](docs/deployment/backup-and-recovery.md) | Bounded quote history, the intelligence ledger and the private testnet execution journal have separate lifecycles. The public container stores history and signals under `/data` and skips the journal and testnet session. |
| [Alchemy](docs/integration/track-j-native-elysium-integration.md) | Optional chain-checked RPC fallback for `cmd/elysium-probe` with a server-side key. |
| [QuickNode Streams](cmd/elysium-streams/README.md) | Separate opt-in receiver for authenticated Elysium mainnet EVM blocks with reorg recovery. EVM transactions cannot establish native HIP-4 activity. |
| [Market Pulse](docs/integration/track-n-coingecko.md) | CoinGecko supplies optional USD context for BTC, ETH, HYPE and SOL. Hyperliquid perp candles provide additional chart context. Underlying prices do not determine outcome settlement. Review attribution and commercial licensing before use. |
| [Codex research](docs/research/codex-integration.md) | Proposed EVM wallet and DEX enrichment only. Integration is deferred pending coverage, cost and licensing checks. |

The production Dockerfile builds a non-root Go service with the production tag. It rejects CLI overrides and permits only bodyless GET requests on allowlisted routes. Keep credentials server-side. See [configuration](docs/deployment/environment-variables.md), [operations](docs/deployment/production-runbook.md) and [production limitations](docs/integration/track-l-production-readiness.md).

## Verification

From the repository root run the backend checks.

```sh
go mod verify
go build ./...
go test ./...
go test -race ./...
go vet ./...
go run ./tools/check-sdk-docs
```

With the fixture stack running on the ports above, use a second terminal with Chrome installed.

```sh
cd frontend
export BASE_URL=http://127.0.0.1:3106
npm run typecheck
npm run verify:ghi
npm run verify:portfolio
npm run verify:browser
npm run verify:accessibility
```

The [CI workflow](.github/workflows/hip4-go.yml) defines the full regression suite, controlled browser harnesses, offline signing-vector comparison and public-container checks. The harnesses own their API listener. Stop the fixture stack before reusing its ports. Tests use captures, mock wallets and public reference vectors.

## HIP-4 Go SDK

See the [SDK interface inventory](docs/sdk/hip4-interface.md) and the
[pre-v1 developer release proposal](docs/sdk/hip4-developer-release.md).
Run the read-only example with `go run ./examples/hip4-market-data` from
the repository root. It serves historical captures over localhost.

## HIP-4 SDK resilience

Each logical read uses the earlier of the caller deadline and the configured operation timeout. Request preparation, retry delays, admission, and HTTP all share that interval. The initial attempt can use any remaining operation time. A retry must preserve `MinAttemptBudget` at both admission and dispatch. While waiting for a retry, the controller rejects when the later of cooldown expiry and the request's own token availability falls beyond the admission cutoff. Queue position and permit release are variable, so neither is used to predict a deadline miss.

The controller debits weight under its mutex after reserving a concurrency permit and rechecking admission eligibility. The SDK checks the operation deadline and retry reserve again before dispatch. Cancellation or a missed cutoff in that interval releases the permit, and the successful admission's token debit remains. Each HTTP attempt uses the operation context, subject to the transport's own timeout. Permits are released before retry backoff.

The package-internal read path validates and serializes a request once, resolves its fixed endpoint weight, and acquires admission for each HTTP attempt. Complete responses are decoded under the permit. If body processing fails, the SDK preserves eligible HTTP metadata alongside the transport cause. The SDK observes 429 feedback before releasing the permit, including on the final attempt. Retry eligibility checks terminal cancellation, size, validation, and observation errors first, then the transport cause, then the HTTP status table. Retry scheduling and shared cooldown consume the same normalized duplicate `Retry-After` target.

Default clients share one process-local limiter. Clients given the same explicit limiter share its tokens, queue, concurrency, and cooldown, including across distinct HTTP connection pools. This scope provides no coordination across processes or hosts. Cooldown affects admissions after observation at attempt completion. Attempts already admitted can still complete. The package-internal pipeline serves the public read methods.

Resilience verification uses deterministic virtual-time admission tests from 10 to 500 workers, including a 500-caller overload against a full 16-position queue. The weighted tests inspect recorded post-acquisition timestamps against the token-bucket envelope. Local HTTP workloads use two clients and a shared eight-permit limiter, with reproducible fault schedules that cover transient failures, permanent failures, and complete or interrupted congestion responses. The loopback benchmark includes client and server setup, and its latency and throughput describe that fixture. On an Apple M1 Pro with Go 1.24.4, the 50-read mixed benchmark at `GOMAXPROCS=4` had a median of 704 reads/s and 1,183 HTTP attempts/s across three runs. It used about 1.26 MB and 14.3 thousand allocations per 50-read workload at the median.

## Security

Do not use real funds during development.

Public financial deployment requires independent security review,
economic viability assessment and appropriate legal clearance.
