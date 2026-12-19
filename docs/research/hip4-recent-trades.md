# HIP-4 recent trades

| Evidence | Conclusion |
|---|---|
| Verified by historical fixtures | The `coin` parameter takes a HIP-4 `#` coin. The populated fixture contains quoted `px` and `sz`, integer `time` and `tid`, text `side` and `hash`, and an ordered address array in `users`. Distinct rows share hashes. Both side captures for outcome 62958 contain empty arrays. |
| Verified by Hyperliquid's notation guide | Trade side represents the aggressing side. `B` and `A` are bid and ask. The REST fixture does not establish which element in `users` belongs to which participant role. |
| Verified by published rate limits | The general information-endpoint base weight is 20. `recentTrades` also incurs weight per 20 returned items. |
| Unverified | A guaranteed maximum trade count or response size, surcharge rounding, accounting for interrupted and unsuccessful attempts, and trade ID uniqueness. The information API's time-range pagination rule supplies no bound for this operation. |

The fixed-weight read pipeline rejects `recentTrades`. A client-side byte limit only bounds local reading and cannot cap the number of records the server charges for. The SDK also uses `OutcomeTrade` for the [public WebSocket snapshot](hip4-market-activity.md). This separate channel provides a recent batch without a pagination or cross-batch deduplication guarantee. Keep source network provenance alongside each decoded dataset.

Sources are Hyperliquid's [rate limits](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/rate-limits-and-user-limits), [notation](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/notation), and [information API](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint), plus the repository's [trade capture](../../experiments/hip4/trades-14911.json).
