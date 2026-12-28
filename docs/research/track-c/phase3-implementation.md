# Approved Phase 3 implementation checkpoint

Branch: `track-c/protocol-verification`, based on research commit `0996a9f1073e978d216642da6b58596b27d8f783`. Maintainer approval: “approved proceed.” on 16 December 2026, covering the five-item scope in reverification-2026-12-16.md. ADR 0002 is accepted within that scope. The checkpoint SHA is recorded in Git history and the handoff.

## Result and boundaries

The existing application now exposes closed, network-qualified runtime capabilities and provider/freshness disclosures. Read operations have bounded coalescing, caching and ingress controls. A separate execution package implements exact structural validation, simulated lifecycle transitions and durable local recovery tests. It is not wired to the public API, a wallet, a signer or a financial transport.

No native execution provider is enabled. No transaction, fee approval, signature request, agent registration, contract deployment, bridge or main merge was performed. This is an approved nonfinancial implementation checkpoint, not an end-to-end trading demonstration or proof of Elysium-native financial execution.

## Files and implementation

| Area | Files | Behavior |
| --- | --- | --- |
| Runtime policy | `internal/capabilities/registry.go` and tests | 19 operations per network, immutable policy version, evidence date/path, selected read provider and explicit disabled-operation blockers |
| Read operations | `cmd/outcomes-api/operations.go` and tests | Bounded cache/workers, caller admission, request correlation, sanitized structured logs, health/readiness, metrics |
| API integration | `cmd/outcomes-api/main.go` | Capability endpoint, provenance, exact timestamps, canonical identifiers, bounded headers and graceful shutdown |
| Simulation input/lifecycle | `internal/execution/intent.go` and tests | Exact validation, immutable bindings, separate simulated authorization/dispatch/observation, original-provider enforcement |
| Durable simulation recovery | `internal/execution/journal.go` and tests | Append/fsync journal, exclusive ownership, bounded replay, crash-to-Unknown recovery |
| Existing UI | `frontend/src/lib/api.ts`, `components/shell.tsx`, `components/ui.tsx`, `app/markets/[id]/page.tsx`, `app/globals.css` | Network-validated reads, policy disclosure, visible blockers and fixture/source freshness within the established layout |
| Browser verification | `frontend/capabilities.mjs`, existing verification scripts, package.json | Capability/failure/network-mismatch tests; configurable `BASE_URL` for isolated local servers |
| Decision/evidence | ADR 0002, Track C index/plan and this report, dated verification summary | Approval scope, operational limits, results and remaining gates |

SDK source and arithmetic/transport/admission policies are unchanged. No new dependency was added and the frontend lockfile is unchanged.

## Provider selection and API contract

`GET /api/capabilities?network=mainnet|testnet` returns the standard network/mode envelope plus application-policy provenance. The payload has `version`, `network`, `evidenceDate`, `evidence`, `execution: "disabled"` and operation records. Enabled observations select Hyperliquid; disabled operations have a null provider and a blocker. Unknown networks fail. Runtime policy cannot be enabled through environment variables or edited research JSON. A regression test prevents it from exceeding the reviewed research inventory.

The policy describes implemented operation types, not a promise that every requested historical capture exists or a live provider is reachable. Position ownership means observing native balances, not creating or authenticating ownership. Settlement reporting means an HTTP observation, not financial settlement execution. Elysium remains the preferred future provider when its per-operation interface is verified. Mainnet HIP-4 builder compatibility is explicitly Unverified; no application fee is collected on either network.

All successful API observations include provider and observation-kind provenance. Historical fixtures retain null retrieval time and are labeled historical with unverified current freshness. Upstream retrieval time is stamped after the SDK read and remains unchanged on cache reuse. Book source timestamps remain exact millisecond strings, including values above JavaScript's safe integer range. Retrieval time is not a guarantee of source freshness. The frontend rejects a response whose network differs from its requested source; capability payload network is also checked.

`/api/status` remains compatible but explicitly reports disabled execution. The API exposes no execution or journal write routes; non-GET requests return 405. Native signing adapter implementation is deferred under the approved conditional item: HIP-4 precision, signing compatibility and activation evidence have not closed their gates.

## Read budgets and operational behavior

| Limit | Policy |
| --- | --- |
| Ingress | One process-wide token bucket: 10 requests/second, burst 20; 429 includes Retry-After |
| Concurrent caller work | 32 requests; excess fails 503 without an unbounded queue |
| Coalesced workers | At most 8 unique public reads; 12-second worker deadline; shutdown cancels workers |
| Cache memory | At most 64 entries and 8 MiB retained body data; 2 MiB serialized response bound |
| TTL | Metadata 30 seconds, books 1 second, settlement reports 10 seconds |
| Accounts | Balance responses bypass caching/coalescing; callers still share ingress and SDK admission |
| Errors | Not cached; no stale-on-error response substitution |
| HTTP | 16 KiB headers, 5-second read-header, 10-second read, 20-second write, 60-second idle timeout |
| Shutdown | Signals stop readiness/intake, cancel detached workers and allow up to 15 seconds for HTTP shutdown |

Keys include source network and canonical public read path; mode is fixed for the lifetime of an API instance. Unknown query parameters, malformed query encoding and duplicate network keys fail before upstream dispatch. A canceled coalesced waiter does not cancel another's read. Detached work remains bounded by worker capacity and deadline. Cached responses preserve original provenance; `X-Observation-Cache` identifies hit/miss/coalesced/bypass. Browser/proxy responses remain `no-store`.

SDK clients continue to use the existing process-wide shared admission controller, cooldown and read retry budget. These application bounds supplement that controller; they do not replace upstream weights. Fixed-weight native status readers and dynamic fills/trades were not added. The live recentTrades restriction is preserved.

`GET /healthz` checks process liveness. `/readyz` checks local initialization/draining state, without spending upstream capacity; it does not assert upstream reachability or financial readiness. `/metrics` returns aggregate requests, errors, rejections and cumulative duration in microseconds, without account labels. Logs use generated request IDs, status/duration and sanitized error type/provider/network. Incoming request IDs, raw URLs, account paths, signatures and raw upstream errors are not logged.

This policy is for a single process. It does not coordinate IP-wide budgets with another service or multiple replicas. Shared egress deployments require an explicit coordinated admission arrangement or conservative assigned budgets before production. The public global ingress budget can be exhausted by one caller; a deployment needs appropriate ingress protections. No unbounded per-IP map, Redis or distributed queue is introduced.

## Simulation and journal contract

Every record is `mode: simulation`. The public application does not expose these records. Simulated authorization accepts only a fixed simulation marker and is not wallet-signature verification. There is no way for this module to submit a native order. Event timestamps are simulation inputs, not authoritative protocol time.

Bindings retain provider, native network, owner, signer, outcome ID, side, encoded asset ID and client order ID. Price, quantity, direction, TIF and expiry belong to the frozen intent. Identifiers stay in strings. SDK checked encoding and exact decimals validate namespace relationships and notional. The conservative simulation policy requires canonical IDs, nonzero addresses, a 128-bit lowercase hex client ID, positive size, price strictly between zero and one, up to 128 integer and fractional amount digits, and one of the candidate limit TIFs. These are application simulation bounds, not claims of the protocol's executable tick, lot, size or notional rules. No value is silently rounded.

Lifecycle transitions distinguish draft, authorization, dispatch, open/partial/filled, cancellation pending, cancellation, rejection, pre-dispatch expiry and ambiguity. A partial fill cannot regress or exceed quantity. Native order identity cannot change once correlated. A cancellation does not erase prior fills; an open observation during a pending cancellation retains the pending state. Expiry cannot erase an already dispatched order. Terminal simulated observations cannot be overwritten. A mismatched provider/network/owner/asset binding is rejected.

The local POSIX journal uses a private directory and a 0600 regular file, rejects final-component symlinks, and takes a nonblocking exclusive file lock. It writes an event and fsyncs before exposing the resulting record. Record sequence, schema and transitions are validated on replay. Limits are 1,000 intents, 16 KiB per event and 16 MiB per journal. It does not rotate or discard financial identity records automatically.

An interrupted dispatch or cancellation recovers as Unknown and cannot dispatch again. An ambiguous append/fsync error poisons the current handle until it is closed and reviewed/reopened. Lookup distinguishes a missing intent from an unavailable or poisoned journal; missing recovery evidence is never represented as an empty account/order record. A torn or invalid journal fails closed; the implementation does not truncate evidence or assume the last operation failed. Recovery requires review of the preserved file and original authoritative state before any future live integration. Do not delete the journal to clear an uncertain operation.

This is local application recovery metadata, not an asset ledger, cryptographic audit log or exactly-once protocol guarantee. It assumes an honest local filesystem and exclusive single-process ownership. Network filesystems, multi-host writers, hostile local file modification and disaster recovery are outside this checkpoint. Its simulation authorization, event input and status handling must never be exposed as a real execution API. A future live adapter needs verified signatures, nonce ownership, expiry domain, precise order constraints and admitted authoritative reconciliation evidence.

## Financial invariants and evidence

| Invariant | Current enforcement and validation | Pending live proof |
| --- | --- | --- |
| Valid user authorization | No signer/financial transport; simulated auth cannot dispatch before its own explicit marker | Native signature/domain and permission verification |
| No application custody | No collateral/account key/withdrawal/bridge paths added | Native trade-owner linkage during approved testnet execution |
| No automatic uncertain duplicate | Durable dispatch marker; crash, ambiguous sync and concurrent-dispatch tests | Authorized native response-loss experiment |
| Provider consistency | Frozen bindings; changed provider/account/asset/network rejected in tests | Native oid/cloid reconciliation |
| Network isolation | Cache keys, runtime policy, API query checks, frontend mismatch rejection | Per-network native signer and funding verification |
| Exact financial values | SDK decimals and checked IDs; quantities above JS safe range preserved | HIP-4 tick, lot, minimum and charged fee evidence |
| Settlement observations stay observations | HTTP provenance; no payout mechanism | Native balance credit/rounding verification |
| Pending differs from confirmed | No trading UI enabled; simulated state records explicitly labeled | Authoritative acceptance/fill observation |
| Transparent fees | No fee request or collection; builder blockers disclosed | Approved fee cap and fill attribution |
| Unsupported operations disabled | Closed registry, tests and no write routes | Per-capability evidence and explicit future activation |
| Ownership represented accurately | UI discloses native Core assets and account observations | Independent account exit test |
| Independent asset access | No custody or asset access dependency introduced | Native revocation/independent cancellation test |

## Verification performed

- `go test -race ./...`: passed across application, new internal packages, examples and unchanged SDK.
- `go vet ./...`: passed.
- 14 new Go unit/scenario tests plus lifecycle fuzz target cover capability safety, admission/queue bounds, cache/network/provenance preservation, canceled waiters, shutdown, journal file safety, partial fills, cancellation races, ambiguous durability and recovery. The existing exact-text API regression remains passing.
- `go test ./internal/execution -run '^$' -fuzz FuzzLifecycleInvariants -fuzztime 5s`: passed, 569,211 executions in this run. This is deterministic model testing, not a native protocol experiment.
- A child process exits without closing its journal after a persisted simulated dispatch; reopening records Unknown and rejects another dispatch.
- Python registry validator: 38 entries valid; all 5 adversarial tests passed.
- Frontend typecheck and optimized production build: passed using the installed Next.js guides and existing dependencies.
- Browser capability tests: provider/network disclosures, disabled trading under missing capabilities, builder network scope, zero wallet requests, zero API writes, and rejection of an intentionally mismatched observation network.
- Existing interactions: search, card view, both sides/networks, grouped questions, present/absent settlement and invalid-address handling passed.
- Existing responsive verification: 24 page/viewport combinations passed; no overflow or page errors.
- Existing accessibility verification: no Axe WCAG A/AA violations on the four checked pages; dialog Escape and mobile navigation passed. This is an automated sample, not a complete accessibility certification.
- Mobile market detail screenshot inspected. Existing design system preserved.

Browser tests used local fixture API port 8181 and production frontend port 3100 to avoid disturbing the original checkout's servers. No live upstream experiments or financial calls were needed. Verification summary is in `experiments/track-c/phase3/verification.json`; detailed browser images/results were produced under `/private/tmp/elysium-track-c-browser`.

## Reproduction and next dependencies

```sh
go test -race ./...
go vet ./...
go test ./internal/execution -run '^$' -fuzz FuzzLifecycleInvariants -fuzztime 5s
python3 tools/track-c/validate_registry.py
python3 -m unittest discover -s tools/track-c -p 'test_*.py'
go run ./cmd/outcomes-api -mode fixture -addr 127.0.0.1:8181
```

In another terminal, from `frontend/`, use the installed lockfile dependencies:

```sh
npm ci --ignore-scripts
npm run typecheck
OUTCOMES_API_URL=http://127.0.0.1:8181 npm run build
npm run start -- --port 3100
```

From another frontend terminal run `BASE_URL=http://127.0.0.1:3100 npm run verify:capabilities`, `verify:interactions`, `verify:browser` and `verify:accessibility`. The browser scripts require Chrome. Use `ARTIFACT_DIR` for the latter two scripts to choose an evidence directory.

The approved nonfinancial scope is implemented. Gates A/F still need verified executable HIP-4 precision/signing and approved native transaction evidence. Gates B/C need write-owner linkage and actual native settlement credits. Gate D needs fee eligibility/approval and charged-fee attribution. Gate E needs published activated Elysium address/ABI/units and HIP-4 vectors. Hackathon readiness still needs meaningful verified Elysium functionality and sponsor/hybrid eligibility evidence. No additional infrastructure or financial contract is justified by the current evidence.
