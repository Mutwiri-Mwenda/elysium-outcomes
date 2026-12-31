# Native readiness · 31 December 2026

## Evidence and routing

Replayed [the public read probe](../../tools/track-j/probe.py) from 10:57:22 to
10:57:46 UTC against both official RPCs and Hyperliquid info. These were
separate latest calls, unsuitable for a composite trade decision.

* Testnet 99801 returned healthy status at 10:57:30 UTC, Core height 835454639,
  source 1798714650306 ms. Outcome 30003 reported active, question 2008.
  The later side-0 BBO was 49000000 / 51000000 in raw units. Book pages and
  balance returned ABI data. Registry 0x3335 returned lanes 0x3333 and 0x3334.
  Empty account pages do not establish account coverage.
* Mainnet 99901 returned empty 0x for status, outcome 53892, book, account
  and registry calls. Unsupported in this observation. Never interpret as zero.
* [EL1Read](https://elysium.kinetiq.xyz/docs/el1read-available-data.md)
  is sequencer-attested. Keep the existing testnet-first policy for one
  side book, one outcome balance and settlement. The API checks the pin,
  identity and source freshness plus receipt freshness before responding.
  Reject a whole bad preview and attribute the direct read. Catalogue,
  full balances, streams and account history stay direct. See
  [policy](../../internal/capabilities/routing.go) and [handler](../../cmd/outcomes-api/preview.go).
* [EL1Write](https://elysium.kinetiq.xyz/docs/el1write.md) remains testnet
  alpha. Lane discovery proves neither link authority nor matching. Require
  verified emitter ownership, account permissions, lane-specific callback
  budget, expiry, replay handling and independent Core reconciliation before
  any write adapter. A transaction receipt or callback alone cannot prove a fill.

## Execution review and owner decision

Keep production read-only. The [adapter](../../internal/hyperliquid/adapter.go)
binds the native intent, wallet, network, provider, side and nonce before
dispatch. A different route requires a new review before authorization.
Submission reserves journal state first. Offline records cannot enter testnet
cancellation. Cancel acknowledgment remains pending. Reconcile on the original
owner and client ID, then check order ID, side, limit, size and monotonic fills.
Reject contradictory rejection quantities. Deduplicate the bounded fill window
by order and trade ID. A missing row, unknown status, transport failure or crash
requires original-provider investigation, never another submission.

[Pending plan](../../config/native-testnet.pending.json) is unapproved with no
valid time window. Proposed ceiling remains one testnet post-only buy, 11074
side 1, 100 at 0.10, maximum 10 mock USDC. Before separate owner approval
recheck active outcome, non-crossing ask, tick, lot, minimum, fees, role,
available funds, exact owner, UTC bounds and an empty or reconciled journal.
Stop on any mismatch. Do not substitute a market or assume approval to fund.
Require separate explicit cancellation authority for one remaining open order.
After any attempt retain redacted status, fills, balance delta and unresolved
exposure. Stop until terminal evidence agrees. No automatic retry or rollover.
