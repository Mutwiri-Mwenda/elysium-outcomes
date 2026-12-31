# Trading readiness

Baseline f80e68ec82003a2499d6405b29fa3a28701b1041 already included the SDK, exact arithmetic, provider binding, signing, nonce reservation, testnet plan, durable journal, cancellation and reconciliation. Treat Tracks A–J and the older deployment work as prior work for eligibility disclosure. Confirm organizer rules before attributing any of it to this submission.

The local portfolio and terminal now filter session records by testnet and connected owner, and the terminal also checks outcome and side. The session view shows exact filled and unfilled amounts, authorization expiry and recorded venue status time where present. Older records may lack that timestamp. The journal rejects older status timestamps even if the delayed report claims a complete fill. Existing monotonic fill and immutable binding rules still apply. Unknown submissions stay with the original provider. An acknowledged cancellation remains pending until native evidence resolves the order. Only the existing local gated session can take action.

Unheld equals reported total minus hold using exact decimals. It may change before authorization. It is not proof of spendability. The session ledger is local history only. Full account-wide orders, average execution price, historical fills, valuations and P&L remain unavailable without sufficient authenticated identity, matched fills and cost basis. Settlement stays on the existing market report view. No missing basis is treated as zero.

## Read-only preflight

Run `go run ./cmd/testnet-preflight` in the worktree containing the unchanged pending plan. Inspect complete and every field even if the process succeeds. The command makes public reads only. It checks for a local journal without opening or creating it. If present, inspect original records on the owning local instance before considering any authorization. Never copy journals into production.

The 19 December capture in experiments/track-kl/preflight.json matched outcome 11074 side 1 and observed an ask of 0.47 above the proposed 0.10 buy. Pinned constraints are tick 0.00001, lot 1, minimum 1 USDC and no proposed builder or buy fee. Quantity 100 gives exactly 10 mock USDC. The role read did not establish an account, available USDC was unavailable and the current fee and precision source was not verified. No journal existed in this checkout at capture. The plan remains unapproved and blocked. Do not infer zero funds or assume the ask persists.

Before any separately authorized session verify a funded user in standard/default mode, at least 10 available testnet spot USDC, exact market definition and fee scales, pinned official client rules and current non-crossing ask. Enforce existing 15-second observation and 30-second book checks at dispatch. An expired or changed market requires a separately approved replacement. Never retry ambiguous submissions.

Mock provider tests cover wallet discovery, switching, refusal and bounded order flow. Phantom extension compatibility remains unverified. Local requests retain host, origin, CSRF, size, schema and signature checks. No actual wallet signing, authorization, transfer, order or cancellation occurred.
