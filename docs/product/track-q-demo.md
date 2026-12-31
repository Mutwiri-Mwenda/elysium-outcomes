# Kataret · submission draft

**Pitch.** A prediction price alone cannot tell a trader what size fits the
book. Kataret lets HIP-4 users compare quotes, walk visible liquidity and
inspect settlement exposure before committing funds. Start with existing
Hyperliquid users through a public read-only walkthrough and collect feedback
on missing liquidity and provenance. Fully onchain Elysium execution remains
a goal. This build publishes no contracts and takes no custody.

## Rehearsal · 2 minutes 55 seconds

Use [local setup](../../README.md) in fixture mode for a repeatable fallback.
Label captures onscreen. For live evidence use read-only upstream mode and
select an active testnet outcome. Never present a recording as live.

| Time | Screen and narration |
| --- | --- |
| 0:00–0:25 | Markets. Search 62958 in fixtures or use a current upstream ID. Explain the difference between an indicative midpoint and an executable price. |
| 0:25–0:55 | Open a side, select Watch side, repeat on another market and Compare watchlist. Set a threshold. Show the source time and paused state on fixture data. Never add complementary books together. |
| 0:55–1:35 | Return to a quoted market. Pick an ask and GTC. Enter a small size, then increase the limit and size across available levels. Show filled quantity, worst price, impact versus best, VWAP and any unmatched shares. Use the buy budget and change the payout scenario. These are estimates before fees. |
| 1:35–2:05 | Protocol status and detail. Show an actual testnet Elysium pin and provider on a REST read if available. Explain the stale fallback and identify any subsequent direct stream separately. Show automatic settlement rules and an unavailable report. |
| 2:05–2:35 | On a supported threshold market show licensed CoinGecko input, timestamp and required movement. Explain whether to investigate the market further. Show how unavailable data suppresses comparison. If blocked, label controlled evidence and leave sponsor verification open. |
| 2:35–2:55 | Show disabled trading, account isolation and limitations. Close on the decision to reduce size or wait for liquidity. |

## Architecture and evidence to capture

Next.js → same-origin Go read API → capability registry → testnet EL1Read
or an attributed direct SDK observation. The terminal computes exact draft
costs locally. Capture network, UTC source time, Core height, outcome, side,
provider, input and decision with the matching commit. Show the actual result
of [fresh and stale tests](../../cmd/outcomes-api/preview_test.go).

| Elysium testnet input | Product decision |
| --- | --- |
| 0xe15 status, 0x8f1 book info, 0x8f0 pages, 0x80e BBO and 0x808 spot | Use a coherent pinned book for depth estimates or discard it and label direct data. |
| 0x801 spot balance | Inspect one outcome token for one owner. Full portfolio remains direct. |
| 0x814 outcome status | Distinguish active, reported settlement and unavailable payout. Block settled drafts. |

See [native evidence and approval boundary](../integration/track-q-native.md),
[settlement and fee review](../integration/track-q-settlement.md) and
[production checklist](../deployment/production-runbook.md). No action 17
broadcast, builder revenue, authenticated account credit or live order is claimed.

## Eligibility and handoff

* [TAIKAI guide](https://storage.googleapis.com/taikai-storage/others/0c6e1f10-f941-11f1-b8a5-e33cb9dba678hackathon.md)
  checked 31 December 2026. Confirm [rules](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/rules)
  and [briefs](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/bounties)
  before entry. Individual registration, one project, up to five builders,
  at least one sponsor bounty. Confirm team, licenses and eligibility.
* Prior work includes main 2bcdbe8, all Tracks A–P and these Track Q changes.
  No qualifying build-window commits yet. Record the actual starting SHA
  on 21 January 2027 at 05:00 UTC. Link only subsequent eligible diffs with
  contributor roles. A possible new contribution is a documented comparison
  of depth-limited sizes as underlying thresholds change. Confirm scope first.
* Candidate bounty **Best DeFi Protocol Powered by the Coingecko API**.
  [Endpoint map and licensing](../integration/track-n-coingecko.md) covers
  simple price and market chart. Demonstrate a changed decision using an
  authorized key, keep attribution and confirm commercial rights separately.
  Deployment is optional for this bounty alone. Sponsor acceptance is pending.
* [QuickNode](../../cmd/elysium-streams/README.md) handles authenticated EVM
  blocks only, pending real delivery. [Alchemy](../integration/track-j-native-elysium-integration.md)
  is optional probe fallback. [Codex](../research/codex-integration.md)
  is research only. No credits or additional bounty qualification claimed.
* Main track blocked on owner-approved deployment, example transaction and
  evidence of meaningful precompile use. Read probes cannot supply a transaction.
  Before release require green CI, volume recovery, TLS, disabled execution,
  monitoring, rollback and separate owner sign-off.
* Owner supplies team lead profile, roles, demo URL, video under three minutes,
  [repository](https://github.com/Mutwiri-Mwenda/elysium-outcomes) access,
  eligible commits and sponsor evidence. Check links signed out and grant
  judge access privately. Submit once by 4 February 2027 23:59 ET.
  No registration, submission, deployment or financial action has been made.
