# Track J.3 and J.4 · Native EL1Read

Based on 6acbff0. [ABI, units and trust review](../research/track-j-2026-12-28.md) and [December 28 probes](../../experiments/track-j/el1read/). Public reads only. EL1Write and public financial execution remain disabled.

## Routing

The registry retains the full direct source for each operation. Its native.preferredReads list identifies narrower testnet previews. PreferNative requires runtime evidence for health and each dependency. Only upstream testnet constructs a usable route. Mainnet, fixture reads, discovery, history, streams and whole-account lists retain their direct sources. No execution code uses preview routing.

| Read | Testnet behavior |
|---|---|
| GET /api/markets/{id}/book/{side} | Try l2BookInfo, both page-zero l2Book calls, BBO and spotPx together. Require decimals (8,0), strictly ordered positive levels, exact counts, uncrossed matching extrema and at most 20 levels per side. Otherwise fetch a complete direct snapshot. |
| GET /api/markets/{id}/settlement | Query outcomeStatus. Unknown or missing goes direct. Active returns null with status 1. Status 2 exposes the exact fraction and complement. Status 3 returns settled with payout unavailable and no fractions. No implied void, half payout or zero. |
| GET /api/balances/{address}/{id}/{side} | One outcome token. Fall back to the matching row from direct spot balances. An absent direct row stays absent. |
| Fills and open orders | Internal typed reads only. Populated runtime evidence and coverage checks remain open. No reconciliation or account-history claims. |

Use network=testnet explicitly. Markets and the terminal display the EL1Read preview and identify the independent Hyperliquid WebSocket book when available. The stream replaces the entire displayed ladder. Portfolio's **Check this balance** action keeps the separate observation beside the selected outcome without modifying list totals. A direct fallback discards all native values. No provider switching after authorization.

## Bounds and trust

The private adapter builds only fixed read calls with selectorless ABI inputs except status() at 0xE15. The generic RPC interface still rejects latest. A batch includes chain ID 99801 and health, permits response reordering, matches unique IDs and rejects any missing result, error, empty bytes, excess width, malformed ABI or unexpected length. Three-second deadline, shared admission, 1 MiB HTTP limit and 16 KiB per call. No redirects or arbitrary RPC route.

Require LIVE with reason zero and both reported and local pin age below two seconds. Reject future timestamps. Bypass shared preview caching. Provenance includes UTC retrieval, sequencer pin height, time, epoch and reported age. Book time is the pin clock. Live reads can differ from the pin even within a single batch. Neither provider supplies independent state proof. Account pages retain observation heights separately and reject future or more than 100 heights behind. Fill rows preserve exact raw amounts across mixed markets and fee currencies. Never apply outcome scales to an arbitrary fill.

## Runtime evidence

On December 28, public testnet reads for +201150 and +201151 matched direct totals of 20 each, held zero and entry notionals 12 and 8. Raw totals 2000000 use 5 decimals. Entry notionals 1200000000 and 800000000 use 8. Outcome 20114 returned status 2, value zero, unknown question sentinel and direct settleFraction 0.0. Direct responses have no equivalent pin. The archived comparison includes selected public rows and request intervals. Both account windows returned empty fills and orders.

The compiled Go adapter independently returned #300030 bid 0.49, ask 0.51, size 20 each and spot 0.50 at pin 831839428, settled 20114 at 831839479 and +201150 total 20 at 831839486. Earlier mainnet calls returned empty bytes. Keep mainnet gated until independently verified.

Run go test ./internal/elysium ./internal/capabilities ./cmd/outcomes-api and python3 tools/track-j/test_track_j.py. The account-page tests include synthetic populated ABI rows. They do not establish live trading readiness.
