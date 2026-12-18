
# Kataret

Run the integrated Kataret application with `./scripts/start-local.sh` (Go, Node/npm, Python 3 and curl required). Open http://127.0.0.1:3000; the backend listens on http://127.0.0.1:8080. The default uses historical fixtures. Use `./scripts/start-local.sh upstream` for live Hyperliquid read-only observations. Stop with Ctrl+C before switching modes. Occupied ports cause startup to fail without stopping existing processes.

See the [combined integration report](docs/integration/track-a-track-b-track-c-report.md) for verification and limitations, and the [API baseline](docs/backend/application-baseline.md) for inherited boundaries. Order drafts and authorization previews are offline only. Public financial execution is disabled. Wallet account connection and exact native order-draft export are available. The [native testnet milestone](docs/integration/native-testnet-trading.md) adds a closed-by-default bounded order/cancel flow at `/testnet-trading`, using the proposed Phantom Ethereum owner. See [customer experience and execution progress](docs/integration/customer-market-execution-progress.md) and `/protocol-status` for the detailed availability matrix.

Live mode now streams HIP-4 books into market details automatically, including exact prices, indicative probability, depth, spread and freshness. Fixture mode remains historical. See the [Track D delivery and verification report](docs/integration/track-d-realtime-market-data.md) for the SSE contract, tests, screenshots and operating limits.

Market details include native outcome candles where available, bounded recorded quote history, interactive probability charts, cumulative depth and exact offline order calculations. See the [historical data report](docs/integration/track-e-historical-market-data.md) and [trading terminal report](docs/integration/track-f-trading-terminal.md). To run alongside another checkout, use `API_PORT=8092 WEB_PORT=3103 ./scripts/start-local.sh upstream` and open http://127.0.0.1:3103. Recorded history starts with collection; fixture mode does not manufacture a price history.

Markets now includes compact binary/grouped cards, table, catalysts, quote activity, large evidence-backed signals and a deterministic Ask Kataret desk. A dedicated Liquidity dashboard compares observed books and exact displayed-depth costs. See the [Track G discovery report](docs/integration/track-g-market-discovery.md), [Track H intelligence report](docs/integration/track-h-market-intelligence.md) and [Track I liquidity report](docs/integration/track-i-liquidity-intelligence.md). Run alongside existing checkouts with `API_PORT=8093 WEB_PORT=3104 ./scripts/start-local.sh upstream` and open http://127.0.0.1:3104. Optional AI stays unavailable without server configuration and separate billing authorization; deterministic features need no paid provider.

**The future is a market.**

Kataret is the application brand. Elysium and Hyperliquid identify its underlying infrastructure and execution providers. The repository name `elysium-outcomes`, Go module path and existing technical identifiers remain unchanged. See the [product identity guide](docs/product/identity.md).

## Overview

Kataret is a non-custodial prediction market application designed
to mirror existing Hyperliquid HIP-4 markets on Elysium.

Hyperliquid remains the authoritative source of market definitions and
settlement. Elysium is the intended execution and application layer,
subject to protocol feasibility verification.

## Core Principles

- Preserve original HIP-4 market definitions and resolution rules.
- Maintain user control over funds and positions.
- Prefer native liquidity and protocol interoperability.
- Verify protocol capabilities before implementation.
- Maintain collateral solvency and financial integrity.
- Minimize trust assumptions.
- Never introduce a centralized financial ledger.

## Technology Stack

- Backend and SDK: Go
- Smart contracts: Solidity and Foundry
- Frontend: Next.js and TypeScript
- Database: PostgreSQL
- Infrastructure: Docker and GitHub Actions

## Development Status

Milestone 0: Protocol feasibility research.

The project is experimental and is not intended for real-money trading.

## Development Roadmap

- [ ] Milestone 0: Protocol feasibility
- [ ] Milestone 1: Go HIP-4 SDK
- [ ] Milestone 2: Market research infrastructure
- [ ] Milestone 3: Architecture decision
- [ ] Milestone 4: Market indexer
- [ ] Milestone 5: Elysium smart contracts
- [ ] Milestone 6: Consumer application
- [ ] Milestone 7: End-to-end testnet
- [ ] Milestone 8: Production readiness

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
