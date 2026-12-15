# HIP-4 read-domain schema

## Evidence and scope

This audit uses the repository's historical `experiments/hip4` captures added in `00ebf77`. Counts describe those files. **D** marks official documentation, **O** a directly observed fixture, **R** a report, and **U** an unresolved protocol property.

- [HIP-4 mechanics](https://hyperliquid.gitbook.io/hyperliquid-docs/hyperliquid-improvement-proposals-hips/hip-4-outcome-markets) and [Asset IDs](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/asset-ids) document two sides and the difference between outcome, asset, and token representations.
- [Spot information API](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint/spot) gives examples for outcome metadata, templates, settlements, spot balances and asset contexts. Its minimal outcome example omits `quoteToken`, even though every captured outcome includes it.
- [Deployer actions](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/hip-4-deployer-actions) describes template roles, numeric references, and settlement fraction bounds. Its testnet scope describes actions. The mainnet read fixture includes deployer metadata. These sources describe different surfaces. Action requirements such as venue syntax, permitted variants, and empty settlement details are outside the read-model contract.
- [General information API](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint) and the [official Python SDK](https://github.com/hyperliquid-dex/hyperliquid-python-sdk/blob/master/hyperliquid/info.py) corroborate spot-balance and L2 request/response shapes. The inspected Python information client provides no typed outcome schema. The [official HIP-4 testnet announcement](https://t.me/s/hyperliquid_announcements/527) reports the staged rollout (R).
- [Architecture ADR](../adr/0001-protocol-architecture.md) and [feasibility audit](feasibility-summary.md) leave authenticated settlement for Elysium unresolved (U).

## Field matrix

| Surface and fields | Evidence and observed shape | Model treatment |
|---|---|---|
| `outcomeMeta.outcomes` | D example and O arrays in both metadata captures | Require array for a snapshot. Preserve an empty array. |
| `outcome`, `name`, `description` | D numeric index and text. O unsigned integers and strings, including empty descriptions | Exact unsigned storage. Require these fields for a supported definition. Keep text verbatim. |
| `sideSpecs[].name` | D exactly two indexed sides and metadata labels. O two objects per outcome, including Long/Short, team labels and template placeholders | Preserve array order and raw labels. Enforce length two. No fixed Yes/No mapping or template expansion. |
| `quoteToken`, `venue`, `deployerFeeScale` | O strings. All captured quote tokens are USDC. Venue and scale are sometimes omitted. D minimal example omits quote token. Per-outcome fee scale is documented for template deployments | Optional nullable fields. Preserve fee spelling as exact decimal. No quote default or fee calculation. |
| `questions[].question`, `name`, `description` | D numeric index and text. O integers and strings | Require ID and text fields for recognized question objects. |
| `fallbackOutcome`, `namedOutcomes`, `settledNamedOutcomes` | O integer, array of integers, array of integers. D documents the fallback relationship | Optional references and lists. Preserve empty/null/absent states. Detect duplicates within each named list. Snapshot membership and payout checks are outside structural validation. |
| `deployers[].deployer`, `venue` | O 20-byte hex address text and venue string | Check address representation. Preserve case and venue spelling. |
| `deployers[].subDeployers` | O array of two-element tuples `[action, addresses]`, including empty lists. Action names are strings | Enforce tuple shape and address syntax. Accept future action names. Metadata conveys a reported registration. |
| Root `questions`, `deployers`, `feeScale` | O arrays and decimal string. D minimal response omits all three | Optional nullable values. Root fee scale remains uninterpreted. |
| `outcomeTemplates[]` | D `id`, `name`, `description`, string/object `role`, and `keywords` as string pairs. No capture in the repository (U for live variants) | Validate text and pair shape. Preserve role JSON, including future string/object variants. |
| `settledOutcome` | O three objects and one literal null. D reports a settlement object | A nil pointer represents an absent report. Active, expired, and resolved lifecycle states remain outside this model. |
| Settlement `spec`, `settleFraction`, `details` | D example and O nested outcome, quoted decimal, and text. D documents closed interval [0,1] and scalar settlement support | Require the observed core fields. Check [0,1] exactly. Preserve details without template interpretation. |
| Settlement `question` | O omitted for the standalone sample, present in both grouped samples | Optional nullable text-bearing question report. |
| Settlement `question.question` | O tagged object `{"active":1283}`. Alternative lifecycle tags are U | Expose the active ID where present. Preserve future reference fields without interpreting their states. |
| `l2Book` | D/O object, `coin` string, integer `time`, two arrays of levels with quoted `px`/`sz` and integer `n`. O null invalid-side capture | Exercise exact price/quantity representation with captures. Book model and null endpoint policy belong to 1.8. |
| `recentTrades` | O empty arrays and trades with string `coin/side/px/sz/hash`, integer `time/tid`, address array `users` | Verify value representation and integer form. Trade model belongs to 1.9. |
| `spotClearinghouseState.balances[]` | D/O `coin` string, numeric `token` on spot entries, omitted on outcome entries, quoted `total/hold/entryNtl` | Model one balance entry and preserve token omission, explicit null, and token zero separately. Balance endpoint belongs to 1.10. |
| `spotMetaAndAssetCtxs` | D/O metadata-object/context-array pair. O token metadata has both integer `index` and hexadecimal string `tokenId`. Context decimal values are quoted | Keep token index and opaque token ID distinct. Exercise exact values with the captured pair. Full contexts model is deferred. |

### Network observations and unresolved questions

The mainnet metadata fixture contains 322 definitions, 27 questions and four deployers. The testnet fixture contains 723 definitions, 131 questions and 105 deployers. Observed outcome ID ranges are 1472–66463 and 10217–28683 respectively. The fixtures have 8 and 112 outcomes without a venue, and 21 and 531 without a per-outcome fee scale. No literal null appears in those outcome, question or deployer objects. Testnet has 91 settled named references absent from its outcome array. The three populated settlements and the separate testnet null capture are historical observations. The captures include unresolved label placeholders, which remain text.

Protocol-wide ID upper bounds and universal field presence remain U. `uint64` is an SDK storage bound for nonnegative wire integers. The encoding arithmetic and its tighter admissible bounds belong to Process 1.5. The absence of a reference or settlement report authorizes no lifecycle inference. No API response is treated as an authenticated proof.

## Modeling decision

Use one JSON-facing Go model per supported domain shape, with temporary decode targets where structural checks matter. Public values use distinct identifier types, exact fixed-point decimal text, and an optional value type for absent/null/value. An empty decimal string is invalid. Accept a signed decimal syntax in the shared representation and apply a bounded interval only to settlement fractions. There is no universal scale, rounding, exponent interpretation, address case normalization, or payout computation.

Reject missing/null core fields, wrong JSON types, duplicate recognized fields, out-of-range storage integers, malformed tuples, duplicate outcome and question IDs, and duplicate deployer venues as defensive SDK policy. Unknown ordinary object keys are ignored. Retain opaque JSON for template roles and extensible settlement reference fields, where removing unknown variants would discard semantic data. Discard failed decode results and replace reused destinations only on success. JSON output preserves recognized semantic values, presence, and tuple shapes. It may omit unknown ordinary properties and does not promise byte identity.

The exact decimal type accepts fixed-point strings and keeps their original precision and spelling. A settlement fraction additionally validates the documented interval. JSON decoding validates its temporary target before replacing the receiver. The exported value types support direct construction, so callers can use `Validate` on manually assembled values where provided. `Optional[T]` works with Go's `omitzero` field tag, and values explicitly set to null use `Null[T]()`.

On Go 1.24.4 with one logical CPU on an Apple M1 Pro, three fixture benchmark samples put median decode and validation at 5.29 ms for the mainnet capture and 13.30 ms for the testnet capture. Validation of already decoded outcomes was 4.31 µs and 6.73 µs respectively, with zero allocations. These are fixture measurements for the local decoder.

## Outcome identifiers

The official Asset IDs guide documents the numeric side encoding as `10*outcome + side` for side 0 or 1. Coin names use `#`, token names use `+`, and the outcome asset formula adds 100,000,000. The historical mainnet metadata and order books corroborate outcome 62958 with coins `#629580` and `#629581`. The historical balance and trades captures corroborate `+14911` and `#14911` for outcome 1491, side 1. [Asset IDs](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/asset-ids)

The SDK accepts canonical ASCII digits, with a single zero allowed and no padding. Outcome 0 is structurally representable. Its allocation on either network and protocol-wide upper bounds remain unverified. The numeric encoding uses the checked uint64 interval, and the asset representation further reserves room for the offset. At either bound the last digit must identify a supported side. The asset inverse requires outcome context from the caller. A numerical match alone cannot establish membership in the outcome namespace or existence on a network.

## Market metadata retrieval

`Client.OutcomeMeta(ctx)` sends `{"type":"outcomeMeta"}` to `/info` through the canonical prepared-read, admission, and retry path. Its 20-unit weight follows the official general rule for documented information requests outside the listed exceptions. Structural validation takes place at decoding. A malformed or invalid snapshot is an inspectable terminal decoding error. [API hosts](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api) · [Outcome metadata endpoint](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint/spot#retrieve-outcome-metadata) · [Rate limits](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/rate-limits-and-user-limits)

An `OutcomeSnapshot` carries the configured source network, the configured base URL, a local retrieval timestamp, and the decoded metadata. `OutcomeKey` combines a network and outcome index. A custom base URL is labeled with the network selected by the caller. `RawJSON()` gives callers an owned copy of the received JSON value for archiving, including additive unknown fields. It excludes HTTP framing and whitespace outside the JSON value. Snapshot metadata is caller-owned and mutable. The lookup methods scan the snapshot without building an index, and returned model values share the snapshot's slice storage. `QuestionLinks` reports the observed reference roles, including missing historical definitions. A missing lookup supplies no lifecycle classification.

The retrieval timestamp supplies local provenance. Completeness, atomicity, finality, and authentication of the response remain unverified. A consumer needing historical reproducibility can retain network, retrieval time, and raw JSON together.

## Outcome and question descriptions

`ParseDescription(name, description)` works on either an outcome or a question after retrieval. The documented template form puts the identifier in `name` as `template:<id>`. The description uses pipe-delimited fields with the first colon separating a key from its value. The deployer grammar disallows pipes in values and permits colons. The parser preserves the input string, the order and spelling of extracted fields, duplicate occurrences, empty values, and the original segments referenced by diagnostics. Unstructured or malformed descriptions keep their raw text. Unknown templates remain available through generic extraction. [HIP-4 deployer actions](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/hip-4-deployer-actions)

`OutcomeDescription.BinaryPrice()` interprets a verified `binaryPrice` template. It requires `perp`, the exact nonnegative decimal `threshold`, and a valid UTC `time` in `YYYYMMDD-HHMM` form. Where present, `seconds` is a uint64 averaging window in seconds ending at `time`, and `priceDescription` is retained as text. The historical testnet descriptions with three fields leave the two optional fields absent. Missing or invalid required fields, invalid typed values, duplicate known keys, and malformed structures prevent typed interpretation. Unique additive fields and unknown duplicate keys remain available through the generic representation. The parser assigns no payout or lifecycle meaning to sports, draw, fallback, price-touch, scalar, or tournament descriptions. [Outcome template schema](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint/spot#retrieve-outcome-templates) · [HIP-4 deployer field types](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/hip-4-deployer-actions)

The typed reader retains exact decimal spelling and accepts digit padding where it can recover the same value. It uses the documented wire timestamp format without applying the deploy-time future-date window to historical records. Valid market existence and deploy-time template constraints belong to the upstream source.

| Historical description families | Observed fields and variants retained as text |
|---|---|
| `priceTouch`, `priceTouch2` | `perp`, `priceDescription`, `seconds`, `target`, `time` |
| `scalarPrice`, `scalarPrice3` | `high`, `low`, `perp`, `priceDescription`, `seconds`, `time` |
| Sports contest questions | `competition`, `contestType`, `officialSource`, `participantA`, `participantB`, `resolutionDeadline`, `scheduledStart`, `season`, `sport`, `stage`. Some variants add `countedPlay` or `shortNameA` and `shortNameB`. |
| Sports tournament questions and participant outcomes | `competition`, `officialSource`, `resolutionDeadline`, `season`, `sport` on the observed questions. Participant outcomes carry `participant`. |
| Draws and fallbacks | Template-tagged sports draws can have empty descriptions. Untagged draws can use prose. The name `template fallback` has no template ID and the observed description `other` remains plain text. |
| Untagged `Recurring` | Fields such as `class`, `underlying`, `expiry`, `targetPrice`, and `period` remain generic. The official response example also shows this format. |

## Run fixture discovery

From the repository root, run the example against two local servers replaying the historical captures.

```sh
go run ./examples/hip4-discovery
```

The [example](../../examples/hip4-discovery/main.go) uses the public client API to read both networks, select a market, round-trip identifiers for each labeled side, interpret a binary-price definition, and resolve a grouped question with two missing historical definitions. It checks that each network needs only one metadata request. Indexers can retain source network, local retrieval time, and raw JSON. Application backends and frontends can use verified fields and display the actual side labels. Elysium interoperability, smart contracts, and settlement verification still need an authenticated source of market and settlement information.
