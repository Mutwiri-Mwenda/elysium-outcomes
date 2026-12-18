# Unreleased acceptance corrections

The approved minimum is Go 1.26.12. Existing deterministic tests now use stable testing/synctest. Decimal inputs and outputs permit 8,192 coefficient digits, counting zeros. Division accepts at most 128 fractional digits. These SDK resource limits apply independently of protocol limits. Signed crossed-book spreads are preserved. Live recent trades remain restricted by response-dependent admission costs.


## Track D public market streaming

`NewMarketStream` owns lazy, shared mainnet/testnet workers. `Subscribe` returns a context-bound `MarketSubscription` with coalesced `Updates`, defensive `Latest` observations and idempotent `Close`. Interest generations fence final-release/reacquire cycles independently of physical connection generations. Final release reclaims snapshots and bytes atomically with publication. Same-connection ambiguous coin reuse closes the physical session, then recycles with shared-budget pacing; these deliberate recycles do not consume the finite transient-transport failure allowance. Worker lifecycle, physical `Connected` status and book freshness are separate signals. This API reads public market data only.
