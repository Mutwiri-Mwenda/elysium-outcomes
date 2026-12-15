# HIP-4 SDK developer release proposal

Proposed version `v0.1.0`, subject to maintainer review and coordinated integration. Scope is a Go library for public HIP-4 discovery, read-only data and exact calculations over observed values. This proposal creates no release tag or published artifact.

## Release notes draft

| Capability | Status |
|---|---|
| Market metadata, identifier encoding and description parsing | Implemented. Network-qualified reads and original labels, with typed fields for the documented binary-price template. |
| Order books and local analytics | Implemented. Weighted reads, unsigned wire timestamps, exact decimals, per-side quantity and notional depth, top prices, midpoint, and spread. |
| Account observations | Implemented. Preserve spot and outcome entries, token presence and exact reported balances. The arithmetic difference of total and hold is available. |
| Historical settlement observations | Implemented. Preserve historical definitions, optional question information and absent reports. Compute the complementary fraction exactly. |
| Live recent trades | Restricted. Base request weight is 20 plus a response-dependent surcharge. A guaranteed server-side response bound and accounting for interrupted attempts remain unresolved. Offline trade decoding and exact per-record notional remain supported. |
| Subscription feeds, indexing, order placement, signing, custody, bridging, authenticated settlement, settlement execution and collateral redemption | Unsupported. |
| Outcome aggregation options, snapshot timestamp generation, report retention, corrections, settlement finality, and redemption denomination or rounding for Elysium | Unverified protocol semantics. |

Rates and admission remain configured in the existing read pipeline. All three new information calls use their fixed weights and consume a new debit per physical attempt under the same deadline, concurrency and congestion rules. No financial transactions are needed to run the examples. [Rate limits](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/rate-limits-and-user-limits) · [Track B interface](hip4-interface.md)

## Verification and readiness

Run from the repository root using Go 1.24.4.

```sh
export GOEXPERIMENT=synctest
go build ./...
go test ./...
go test -race ./...
go vet ./...
go test -coverprofile=/tmp/hip4-sdk-coverage.out ./...
go tool cover -func=/tmp/hip4-sdk-coverage.out
go run ./examples/hip4-discovery
go run ./examples/hip4-market-data
```

Report coverage separately for the SDK packages, each example, and the repository aggregate. The fixture suite covers metadata → identifiers → books → exact calculations → balances → settlement, plus offline trade calculation and rejection of dynamic-weight requests. Git integration and publishing require their own completion records.

The SDK is a candidate for an initial developer release. Product feasibility remains conditional on liquidity and asset interoperability, authenticated settlement, automated revenue sharing and integration availability. Production financial readiness also requires verified funds and settlement paths, operational controls, independent security review and product-level clearance. [Feasibility summary](../research/feasibility-summary.md) · [Architecture decision](../adr/0001-protocol-architecture.md)
