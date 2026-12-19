# HIP-4 market activity audit, 2026-12-19

## Public reads

Hyperliquid's [asset IDs](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/asset-ids) identify a side by the outcome ID times ten plus the side index, prefixed with `#`. The catalogue reads `outcomeMeta` from the selected network. A question's `settledNamedOutcomes` and the individual settlement report provide HTTP evidence only. A fresh nonempty order book shows observed activity. Neither a listed definition nor an elapsed deadline proves a trading state.

Mainnet metadata included `resolutionDeadline` on sportsContestWinner outcomes and sportsContestResult and sportsTournamentWinner questions. The display preserves the stated clock reading without inferring a time zone. Missing, invalid or conflicting values remain unavailable. [Recurring expiry](https://hyperliquid.gitbook.io/hyperliquid-docs/trading/contract-specifications), decision dates and price observation times have separate labels.

The [WebSocket subscriptions](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/websocket/subscriptions) were checked against both networks. Run the opt-in read with `HIP4_ACTIVITY_LIVE=1 go test ./cmd/outcomes-api -run TestActivityLive -count=1 -v`. On December 19 at 08:12 UTC the mainnet #782060 snapshot reported 6230.06786 in day notional and displayed 12 trades. Testnet #293720 reported 40.8 and displayed four. Values change over time.

- Requesting `activeAssetCtx` returned `activeSpotAssetCtx`. Both coin fields must match. The UI shows `ctx.dayNtlVlm` in quote units for the selected side. Summing both sides could double count activity. The spot context has no verified outcome open interest. Circulating supply has a different meaning.
- The first `trades` batch supplies up to 12 displayed executions sorted by time. The last observed price is withheld if prices disagree at the latest millisecond. An empty batch leaves the price unknown. A batch cannot establish a daily count or uninterrupted coverage.
- The activity API caches observations for one minute per network, outcome and side. Receipt times are independent of trade timestamps. A partial response retains the available channel. [WebSocket limits](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/rate-limits-and-user-limits) apply across clients sharing the IP. Process-local admission reserves two connections for books and two for activity, with a combined ceiling of 29 connection attempts per minute including bursts.

## Costs and probability

[Outcome fee rules](https://hyperliquid.gitbook.io/hyperliquid-docs/trading/fees) apply when closing or settling. Metadata supplies the overall and deployer scales when present. A public book alone cannot determine the user's final charge. The ticket excludes unknown fees.

The application flags stale snapshots, locked quotes and a bid–ask gap of at least ten absolute probability points. This threshold is a display policy. A midpoint does not guarantee an executable price. For immediate fills the one-way spread cost in quote units is half the gap times filled shares. Slippage in basis points measures additional movement from the best executable price to the estimated volume-weighted fill price.
