# Track J native Elysium integration delivery

> Historical report. See the [December 28 activation matrix](../research/track-j-2026-12-28.md) for current HIP-4 evidence and remaining gates.

Starting commit: `a7c811ebafb0743daeb9fbdb1f5b2627e76bc5aa`.
Branch: `track-j/native-elysium-integration`.
Worktree: `/private/tmp/kataret-track-j`.
Target: `track-ghi/market-discovery-intelligence-liquidity` (draft review only).
Final commit and PR are recorded in the delivery response; a commit cannot contain its own hash.

## A. Engineering readiness

Implemented bounded read-only RPC infrastructure and independently exercised both networks. Chain identity is checked before each supported operation. The shared concurrency gate admits at most eight operations; global admission rate is ten operations/second, burst eight. An operation can perform an identity RPC plus its requested RPC. Requests use an eight-second overall deadline per Read, context cancellation, a one-MiB response limit and a read-only five-method allowlist. There is no public arbitrary RPC proxy. Redirects are rejected. HTTP errors retain status/Retry-After, transport errors preserve their cause, RPC errors remain typed. The default client uses native RPC only.

### Optional Alchemy fallback

Set `ELYSIUM_ALCHEMY_API_KEY` in the server environment for `cmd/elysium-probe`. Leave it unset for native-only reads. The probe derives the [Alchemy host](https://www.alchemy.com/docs/reference/elysium-api-faq) from the selected network. Keep the key out of frontend configuration, command arguments and logs.

With fallback configured, native RPC gets half the remaining eight-second budget. A transport failure, HTTP 429 or 5xx permits one Alchemy attempt within the original deadline. Each provider verifies the chain and consumes the shared read budget. A composite observation restarts on the fallback to avoid mixing sources. Chain mismatches, invalid responses, RPC errors and local admission failures stop the read. Probe and system output identify the serving provider. HIP-4 capability routing and financial writes are unchanged.

Strict decoding rejects wrong IDs, wrong versions, null/missing results, result/error ambiguity, duplicate JSON members, excessive nesting, extra envelope fields, trailing JSON and oversized results. Quantities must be canonical lowercase uint64 hex. Call/code results must decode as hex bytes; an empty call is not accepted as a decoded native result. Standard ArbSys version ABI decoding requires one uint256 word fitting uint64 and the documented version offset. Empty native code is not interpreted as absence.

The network-specific capability registry publishes dated connectivity evidence separately from native support. Read policy selects direct Hyperliquid for currently approved operations and annotates API provenance with the native fallback reason. Unknown networks, non-read operations and unverified native capabilities fail closed. An observation eligibility helper additionally rejects unavailable, future-dated or stale observations. It is not a claim that all upstream timestamps are authenticated. No native adapter is eligible without future reviewed implementation and protocol evidence. Streaming, candles and caches retain their established SDK paths; no duplicate RPC probe is added to each market request.

Execution uses the existing immutable provider binding, durable journal and reconciliation state machine. No speculative writer, callback, authorization or provider migration was added. Public execution and fees remain disabled. The protocol-status page preserves existing styles and exposes historical connectivity, per-network evidence time, reported generic read/write design, unverified HIP-4, current provider, fallback and settlement trust. It never labels fixture data or direct Hyperliquid data as native Elysium.

## B. Actual native Elysium functionality

Only network connectivity, block inspection and standard ArbSys version/code inspection are verified here. Both networks returned Nitro ArbOS 61. This is infrastructure integration, not verified native outcome support.

HIP-4 market discovery, EL1Read, EL1Write, order placement, cancellation, native settlement access, authenticated settlement, non-custodial revenue entitlement and a meaningful HIP-4 guard contract all remain unverified or blocked. See the [complete operation matrix](../research/elysium-hip4-compatibility.md), [official/live findings](../research/elysium-precompile-verification.md) and [settlement/revenue analysis](../research/elysium-settlement-and-revenue.md).

## Architecture and files

- `internal/elysium/rpc.go`: network identity, bounded read transport, typed errors, strict JSON/hex, observation provenance and explicit unsupported HIP-4 handling.
- `internal/elysium/system.go`: official ArbSys version inspection pinned to an observed block; not an invented outcome interface.
- `cmd/elysium-probe`: read-only CLI, `-network testnet|mainnet`, optional `-system`.
- `internal/capabilities/{registry,routing}.go`: dated evidence and closed operation-specific read policy; API integration in `cmd/outcomes-api/main.go`.
- `frontend/src/lib/api.ts`, protocol-status page and `track-j.mjs`: schema, disclosure and desktop/mobile safety verification.
- `.github/workflows/hip4-go.yml`: Track J push coverage and new status regression in the existing frontend job.
- Research documents, ADR update and `experiments/track-j/`: source manifests, raw captures, hashes, live RPC observations, fixture test results and screenshots.

## Verification

Passed: `go test ./...`, `go test -race ./...`, `go vet ./...`, `go build ./...`, `go mod verify`, `go run ./tools/check-sdk-docs`, registry validation and five Python registry tests. New deterministic cases cover wrong chain/network, cancellation/deadline, rate limit, admission saturation, malformed/duplicate/trailing/oversized RPC, wrong IDs, invalid hex, empty call, invalid ArbSys ABI/offset, unsupported writes/HIP-4, pinned-block provenance, stale/unavailable selection and API fixture fallback provenance. Existing execution/signing tests preserve provider binding, ambiguity and public financial gates.

The pinned official Python signing source regenerated eight existing public-test-key vectors offline; byte comparison with the committed reference passed. No user wallet signature was requested. Go `govulncheck` v1.11.0 found no vulnerabilities; locked npm install reported zero vulnerabilities. These are tool findings, not a guarantee of absence of defects.

Frontend type checking and production build passed. All 14 existing `verify:*` scripts passed in historical-fixture mode: integration, capabilities, native preparation, wallet, orders, testnet, stream, terminal, GHI, semantics, typography, interactions, browser and accessibility. The standard browser run covered 24 views with zero page errors. Accessibility found no violations on the six checked routes, including protocol status. The new Elysium status regression passed at 390px and 1440px, with no page errors or horizontal document overflow. Screenshots remain under `experiments/track-j/`.

All three controlled Go browser harnesses passed using reserved ports via existing environment overrides: SSE (36.39s), terminal/charts (8.85s) and intelligence/signals/liquidity (36.66s). Their logs and screenshots distinguish controlled observations from live protocol evidence.

An initial attempt to run the historical browser suite against upstream timed out waiting for the hard-coded historical market count. It was rerun unchanged in its intended fixture mode and passed. This was a test-mode mismatch, not evidence of upstream market failure. Upstream read-only capture separately returned 366 mainnet and 725 testnet definitions. A Python document collector failed system TLS certificate validation; selected official documents were successfully retried with curl's working trust store, preserving both failures and successful hashes. The initial wrong ArbSys source path returned 404; the corrected official path was retrieved before any version call. No TLS verification was disabled.

## Local acceptance and limits

Reserved URLs: frontend `http://127.0.0.1:3105`, backend `http://127.0.0.1:8094`, status `http://127.0.0.1:3105/protocol-status`.
Ports were checked before starting services. Only processes started for this assignment were stopped when switching between upstream, historical fixtures and controlled harnesses. Other worktrees and pre-existing services were preserved. Historical charts/terminal/intelligence/liquidity checks are fixture or controlled tests; no claim of independently verified live Elysium outcome streaming is made. CI outcome is reported separately after push; local passing tests do not imply remote CI passed.

## Security findings and remaining protocol blockers

No published callable Elysium HIP-4 interface was established. Present-tense data-page claims coexist with upgrade-dependent overview/writer prose. Neither generic connectivity nor ArbOS 61 proves activation. Version inspection and publisher latency estimates do not verify financial units, completeness, stale behavior or keeper authorization. No state-proof interface or application incentive entitlement was established. Native write callback authentication, event nonce semantics, finality, user linkage and HIP-4 fee compatibility need official evidence.

No financial action, user wallet signature, agent registration, funding, order submission, cancellation transaction, deployment, gas expenditure or fee activation occurred. Existing offline tests use only public deterministic test keys. No new custodial account, synthetic token, independent pool, prediction exchange or payout oracle was created.

## Exact next engineering actions and Elysium questions

1. Obtain an official versioned per-network reader/writer address and ABI, activation block/version, bytecode/source revision where applicable, and a documented HIP-4 example. Is either interface activated on mainnet or testnet today?
2. Confirm the outcome namespace and supported operations: discovery/questions, depth, prices, balances, open orders, history and settlement. Are `#`, `+` and `100000000 + encoding` accepted unchanged?
3. Obtain integer units/decimals, quote identity, source block/time, completeness guarantees, gas/data limits and invalid/unsupported/stale response encodings. What precisely is committed or authenticated?
4. Compare approved current markets against direct Hyperliquid observations on the same network, recording both timestamps and exact values. Add real ABI fixtures only after preserving live evidence.
5. Establish account linkage, trade-only agent scope/revocation, nonce/cloid ownership, supported order types, callback sender/authentication, duplicate semantics and reconciliation. How is native acknowledgement distinguished from keeper acceptance and Elysium inclusion?
6. Ask whether native HIP-4 resolution/spec/fraction/block/time and before/after balances are exposed; identify sequencer, keeper and cryptographic trust independently.
7. Obtain HIP-4 builder eligibility and mainnet applicability, fee authorization/recipient/reconciliation rules and written sequencer-incentive terms for Kataret. Can revenue accrue without custody of principal?
8. Implement one verified reader adapter and matched tests, then the smallest fail-closed guard using official units. Prepare a separate transaction plan for any deployment, signatures or funded test. None is authorized by this delivery.
