# Track G — market discovery and catalysts

Branch `track-ghi/market-discovery-intelligence-liquidity` starts at E/F `b71075b493f9be278a35ae42cfd1b9731469607a`. Existing branches, production and running E/F services are preserved. No merge/deployment is authorized or performed.

## Product

Markets has URL-addressable Overview, Table, Catalysts, Activity and Signals tabs. Compact binary cards, complete metadata-linked question cards, expandable outcomes, a spotlight and featured observed books retain Kataret's Instrument typography and existing colours. Palantis screenshots inform density and hierarchy only. No agents, vaults, tokens, parlays, leverage or other unrelated functionality is added. Landing and E/F terminal design are retained; tablet navigation now collapses before overflowing.

Search, counted category filters, grouped-question filtering, lifecycle filtering, sorting and pagination run on the shared catalogue. Overview pages contain at most 20 catalogue cards; grouping happens before pagination so a question is not split into misleading partial cards. The table has 20 outcome definitions per page. Related membership never implies exclusivity.

Outcome links carry canonical ID, network and side into the existing terminal. Draft links select no price or amount and request no signatures. Original protocol names/definitions/side labels remain available. A documented template placeholder is displayed from its actual corresponding metadata value; unknown placeholders remain unknown.

## Data and truthful rankings

**Verified in implementation/tests:** actual `outcomeMeta` question references form groups. `settledNamedOutcomes` identifies **reported settled**, not authenticated settlement. A current fresh book permits **observed active**; otherwise lifecycle stays unknown. A passed event time does not establish settlement.

Category classification uses metadata families and a conservative reference-symbol allowlist. Known sports families, policy decisions, verified macro references and technology references get their respective categories. Unknown assets/templates remain Other; original strings are retained. No team logos or identities are invented.

The browser uses one shared, network-qualified observations query (5s refresh), never one book request per card. Probabilities, spreads and liquidity derive from observed side-zero books. Side-one prices are not fabricated as complements. Historical fixture prices are marked historical and excluded from fresh rankings. Unknown values sort last in both directions, never as zero. Supported sorts: name, verified event time, observed bid notional, spread and recorded movement. Reported volume remains unavailable. Depth rankings and the depth spotlight concern observed USDC bid notional; no currency conversion is assumed.

Spotlight selection is explicit: fresh observed USDC bid depth, recorded signed movement, or a verified upcoming reference event. Missing required inputs exclude a candidate. Statistics describe the observed subset, not all Hyperliquid liquidity or volume.

## Catalysts

**Reported authoritative semantics:** [official outcome metadata/templates](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint/spot) document Recurring UTC expiry, binaryPrice reference-time semantics and scheduled policy-decision UTC fields. The existing typed SDK validates binaryPrice dates and duplicate fields. A catalyst is a scheduled reference-price observation, expiry or policy event, distinct from a settlement report.

Only those implemented, validated cases receive UTC times/countdowns. Invalid dates, duplicate fields and unsupported sports/other opaque timestamps remain unknown. Catalysts sort chronologically with 24h/seven-day/all filters, category/network controls and at most 100 rows. Unknown-time markets remain in the catalogue. No blanket assumption interprets all `time`/`resolutionDeadline` strings as UTC.

Activity shows at most 100 actual sampled quote observations with previous/current midpoint where known, source time, age, outcome and provenance. It is not an executed trade tape. Existing recentTrades admission restrictions remain unchanged.

## Local operation and evidence

```bash
cd /private/tmp/kataret-track-ghi
API_PORT=8093 WEB_PORT=3104 ./scripts/start-local.sh upstream
```

Open http://127.0.0.1:3104. Use `fixture` for historical captures. Default script ports remain 8080/3000, with conflicts rejected and no unrelated process stopped. Stop this script before changing mode.

**Verified controlled acceptance:** [results](../../experiments/track-ghi/browser/results.json), [overview desktop](../../experiments/track-ghi/browser/overview-1440.png), [mobile](../../experiments/track-ghi/browser/overview-390.png), [table](../../experiments/track-ghi/browser/table-1440.png), [catalysts](../../experiments/track-ghi/browser/catalysts-1440.png), [activity](../../experiments/track-ghi/browser/activity-1440.png). Controlled screenshots are test-only quotes and a clearly identified test timestamp, not actual market claims. Public data and final CI results are recorded in the delivery/PR and shared evidence bundle.

Backend checkpoint `b9bdbc5`; subsequent UI/test/report checkpoints appear in branch history. **Unverified:** complete market-wide prices, arbitrary template deadline semantics, authoritative trade-volume coverage and Elysium equivalents. Public execution remains disabled.

Final controlled browser run passed all workflows with 22 full-page captures across 1440/1280/1024/768/390/360px. Accessibility checks cover every new primary view and mobile overview/signals/liquidity with zero violations; no page errors, page overflow or financial API writes. Final inherited SSE and E/F terminal browser harnesses passed, preserving existing coverage. [Executed results](../../experiments/track-ghi/browser/results.json).

**Verified public-read browser run:** four actual mainnet markets observed, one fresh at the captured instant, and three actual evidence-backed signals. Freshness varies with real upstream messages; the captured counts are not whole-market claims. Deterministic research, liquidity tables, source/network selection and the shared live terminal passed with zero browser errors or financial writes. [Actual public results](../../experiments/track-ghi/live/results.json), [raw public observations](../../experiments/track-ghi/live/public-observations.json), [overview](../../experiments/track-ghi/live/overview-desktop.png). These are separate from the controlled scenarios. No AI calls occurred.
