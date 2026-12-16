# Native execution implementation checkpoint

Date: 16 December 2026. Branch: `track-c/protocol-verification`. Base: `adf862765158741abed2a4dc91cef0e1ddc703ae`. Native implementation source: `83e9213ff3f80cb429cf80bd94b0e738675c30b5` (initial implementation `917fd4ea6e05f76627e889e7d200a331f546020b`, followed by bounded CI/capability/status corrections). Subsequent evidence-only commit identity is supplied by Git history and the handoff. Track A/B ancestors, the acceptance audit and the existing shared-main worktree are preserved. No merge was performed.

## Result

The application now has an offline native Hyperliquid action adapter with independently checked signing commitments, direct-owner signature recovery, injected one-shot transport, native observation readers and durable lifecycle integration. The existing frontend adds exact local order drafts and authorization disclosure. All actual public-network financial execution remains disabled. Native execution has **not** been experimentally verified; no wallet request, transaction, agent registration, contract deployment, bridge or real funds were used.

This completes the supported offline implementation work. It does not close HIP-4-specific executable tick/lot/minimum rules, public wallet compatibility, actual order/fill/settlement behavior, fee attribution or Elysium-native execution. The next concrete experiment is the [first testnet plan](native-testnet-plan.md), with the maintainer-directed owner placeholder. Those unresolved facts remain activation prerequisites rather than invented constants.

## Changed files and native interfaces

| Files | Implemented behavior |
| --- | --- |
| `internal/hyperliquid/authorization.go` | Sealed `PrepareOrder`/`PrepareCancel`; checked outcome assets; exact canonical payloads; ordered MessagePack/action hash/EIP-712 preview; low-S `Verify` recovery pinned to direct owner/signer and network; closed executable constraint gate |
| `internal/hyperliquid/adapter.go` | Default-disabled `Adapter`; fixture-only one-shot HTTP framing; `Submit`/`Cancel` with fsynced dispatch/cancel markers; strict financial response parsing and sanitized failure classification; no financial retry or provider fallback |
| `internal/hyperliquid/reconcile.go` | `Reconcile` on original owner/network/cloid; coin/side/price/size/oid checks; monotonic native status observations; `MatchFills` bounded-window deduplication and binding validation |
| `internal/capabilities/registry.go` | Updated policy version/evidence and blockers to distinguish implemented offline modules from still-disabled native functionality |
| `internal/hyperliquid/fees.go` | Disabled testnet-only builder proposal/cap preview; no fee inserted into actions |
| `internal/hyperliquid/native_test.go`, `testdata/official-vectors.json` | Official-reference vectors, identity/expiry tests, one-shot HTTP tests, failures, crash/restart/cancel races and native-response fuzz target |
| `internal/execution/intent.go`, `journal.go` | Preserve simulation mode; add explicitly `offline_native` action/nonce commitments, separate verified digest context and cancellation authorization; enforce nonce reuse prevention on replay and new records |
| `sdk/hip4/execution_reads.go`, `execution_reads_test.go`, `endpoint_weight.go` | Canonical weighted `NativeOrderStatus`, `NativeOpenOrders`, bounded `NativeUserFills`; default fills budget fails before HTTP; original recentTrades restriction unchanged |
| `frontend/src/components/order-draft.tsx`, market detail page, narrow CSS additions | Existing layout, network/side-bound buy/sell draft, exact price/quantity/notional, provider and authorization preview; state meanings without fabricated executions; no wallet/signing/write flow |
| `frontend/native-preparation.mjs`, `package.json` | New exact-draft/disabled-write browser regression; existing scripts unchanged |
| `.github/workflows/hip4-go.yml` | Track C push and PR coverage; Go build/test/race/vet/module checks, registry tests, independent Python vector regeneration, frontend typecheck/build and fixture browser regressions |
| `tools/track-c/generate_native_vectors.py`, `native-vector-requirements.txt` | Reproducible Python official-reference vector generation, source checksum enforcement and pinned temporary-environment dependencies |
| `tools/track-c/verify_native_interfaces.py` | Four bounded official Elysium page fetches, raw/normalized evidence and redirect/hash manifest; no ABI guessing |
| `go.mod`, `go.sum` | Added `secp256k1/v4 v4.4.0`, `x/crypto v0.62.0` and indirect `x/sys v0.51.0` for signature recovery/Keccak; Go 1.26.12 unchanged |
| Track C README/spec/plan/report and `experiments/track-c/native-execution/` | Current gates, transaction proposal, verification and source evidence |

No existing SDK market-data implementation was rewritten. Its old operations, arithmetic, retry/admission code, fixtures and existing frontend dependency lockfile remain unchanged. New native reads enter the same admitted pipeline, apart from the narrowly bounded maximum-cost fills path that still acquires the same controller on every attempt.

## Signing verification

Eight vectors were generated by loading the official SDK's pinned signing source into a temporary Python environment and calling its payload/action-hash/sign/recover functions. They cover buy, sell, oid cancel and cloid cancel on mainnet and testnet. Go independently matched action JSON, exact ordered MessagePack bytes, action hash, EIP-712 digest and recovered native owner. A uint64 native oid above JavaScript's safe integer range is included. Python regeneration produced byte-identical JSON. These are public deterministic test-key signatures, **not** signatures from a maintainer wallet or evidence of protocol acceptance. Never fund the test-vector address.

Reproduction:

```sh
python3 -m venv /tmp/native-vector-venv
/tmp/native-vector-venv/bin/pip install -r tools/track-c/native-vector-requirements.txt
curl --fail --silent --show-error --max-time 30 https://raw.githubusercontent.com/hyperliquid-dex/hyperliquid-python-sdk/8d8e554faf30b53be91deb69679aba4ee8cdf626/hyperliquid/utils/signing.py -o /tmp/reference-signing.py
/tmp/native-vector-venv/bin/python tools/track-c/generate_native_vectors.py --reference /tmp/reference-signing.py --output /tmp/native-vectors.json
cmp internal/hyperliquid/testdata/official-vectors.json /tmp/native-vectors.json
go test ./internal/hyperliquid -run TestOfficialSigningVectors -v
```

## Enforced invariants and failure evidence

| Scenario / invariant | Actual enforcement and result |
| --- | --- |
| Authorized native binding | Checked H provider, exact asset relationship, direct owner=signer, recovered low-S signature, network source, nonce window and signed expiry; changed network/signer/asset/amount rejected |
| No backend custody | No private-key/signing API; keys only in explicit public test fixtures; no transfer/withdrawal/agent/bridge code |
| Durable submission | Journal reserves immutable native action and nonce before dispatch, fsyncs marker before transport; concurrent/duplicate submit cannot issue a second request |
| Accepted response lost / timeout / 429 / provider outage | Unknown with sanitized class; original identity retained; no retry/provider switch |
| Native rejection | Action-level and per-order definitive errors produce Rejected; malformed/duplicate/case-ambiguous authority produces Unknown |
| Partial/complete fills | Exact quantities; upper bound and monotonicity enforced; stable oid and signed price limits; native recent-window evidence scoped/deduplicated |
| Cancellation/fill race | Cancel acknowledgement remains pending; authoritative fill or cancellation preserves earlier fills; no order expiry inferred from submission expiry |
| Crash before/after dispatch | Actual child-process exit before dispatch resumes only on explicit valid submit; after dispatch reopens Unknown with zero resubmissions; original corrupt-tail/fsync safeguards retained |
| Expired authorization / invalid quantity or price | Rejected before transport; pre-dispatch expiry is terminal only when no dispatch occurred |
| Read rate safety | Status 2, open orders 20; fills maximum 121 prepaid per attempt with cap validation; default 40-unit burst rejects fills; retry debits and canceled requests tested; recentTrades still disabled |
| No simulation authentication upgrade | `simulation:user-confirmed` cannot authorize an `offline_native` record; the reducer/journal remains an internal offline model, not a live authenticated endpoint |
| Frontend honesty | Exact BigInt notional; network/side reset; disabled live controls; no simulated trade records; browser instrumentation observes zero signatures/API writes |

Tests cover the requested successful submit, rejection, accepted/lost response, acknowledgement timeout, duplicate dispatch, partial/complete fill, cancellation/cancel-fill race, process crash before/after dispatch, restart Unknown, incorrect network/signer/asset, expired authorization, invalid price/quantity, rate limiting and outage scenarios. These are **transport/model fixture tests**, not native financial experiments. Dedicated tests preserve file permissions, lock exclusivity, poisoned journal handling and old simulation regressions.

## Independent local verification

Toolchains: effective Go 1.26.12 darwin/arm64, Node 23.11.0, npm 10.9.2, Python 3.14.2, installed Next.js 16.5.2, local Chrome. No project toolchain version or frontend dependency was changed. Go dependency resolution uses the existing module-selected toolchain; the system launcher itself is older. Initial dependency resolution needed the signature library's transitive module checksum. A new test initially exceeded the sustained-plus-burst allowance; its test configuration was corrected without changing production defaults. No failing verification is represented as a pass.

| Command / scope | Result |
| --- | --- |
| `go build ./...` | Passed |
| `go test ./internal/hyperliquid ./internal/execution ./sdk/hip4` | Passed |
| `go test -race -count=1 ./...` | Passed, all tested packages rerun |
| `go vet ./...` | Passed |
| `go mod verify` | All modules verified |
| `go test ./internal/hyperliquid ./internal/execution ./sdk/hip4 -cover` | Passed; statement coverage recorded in evidence (native 80.6%, model 74.5%, SDK 93.0% in that run; later safety tests add cases) |
| `go test ./internal/hyperliquid -run '^$' -fuzz FuzzNativeResponse -fuzztime 5s` | Passed, 292755 executions in recorded run; bounded sampling, not a proof |
| `go test -race ./sdk/hip4 -run 'TestNative\|TestBoundedFills\|TestDefaultFills'` | Passed; default fills admission cannot reach HTTP |
| Python vector regeneration and `cmp` | Eight vectors, identical output; every reference signature independently recovered |
| Registry validator and five Python adversarial tests | Passed, writes remain disabled |
| `npm run typecheck` in frontend | Passed |
| `OUTCOMES_API_URL=http://127.0.0.1:8182 npm run build` | Passed |
| `BASE_URL=http://127.0.0.1:3101 npm run verify:native` | Passed: exact large notional, preview, invalid exponent input and zero signing/writes |
| Existing `verify:capabilities`, `verify:interactions`, `verify:browser`, `verify:accessibility` with same BASE_URL | Passed: capability/failure/network paths, interactions, 24 responsive page/viewport combinations, four Axe pages with no reported violations |
| `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` from repo root | Final scan found no vulnerabilities; initial older crypto selection had module-level unused findings and was updated to v0.62.0 before the final scan |
| `npm audit --json` in frontend | No known vulnerabilities reported |
| `git diff --check` | Passed |

Local browser runs used fixture API 8182 and frontend 3101, preserving existing servers. The narrow new panel was visually inspected at mobile width. Raw textual results, dependency environment pins and source manifests are retained in `experiments/track-c/native-execution/`; browser screenshots/results remain under `/private/tmp/track-c-native-reference/browser`. No contract build/test applies. No live financial tests were skipped silently: they were explicitly prohibited and remain the next authorization boundary.

## CI, Elysium and revenue status

The existing workflow now triggers on Track C pushes and PRs, with independent signing-vector, Go and frontend jobs. The frontend job installs lockfile dependencies and Chrome, starts fixture servers and runs the existing plus new browser checks. The first remote push at implementation `917fd4ea6e05f76627e889e7d200a331f546020b` created [run 49823214848](https://github.com/Mutwiri-Mwenda/elysium-outcomes/actions/runs/49823214848). Its signing-vector job failed at Python setup: moving `ubuntu-latest` resolved to Ubuntu 26.04, without a Python 3.14.2 x64 distribution. The workflow now pins Ubuntu 24.04 to preserve the tested language versions and a stable browser/dependency environment. No Python or project toolchain version was changed to hide that failure. The final native source at `83e9213ff3f80cb429cf80bd94b0e738675c30b5` passed [remote CI run 49824043508](https://github.com/Mutwiri-Mwenda/elysium-outcomes/actions/runs/49824043508): **verify, signing-vectors and frontend all succeeded**. Exact job IDs/times are in `experiments/track-c/native-execution/ci-results.json`. Local checks and actual remote results are recorded separately.

Targeted Elysium fetches at 14:34 UTC found the same reader redirect/upgrade dependence and no usable HIP-4 reader/writer address/ABI pair. No suitable new Elysium capability was established, so no speculative E adapter or existing-order migration was introduced. Meaningful E-native functionality remains an independent gate; H fallback engineering proceeded without waiting for it.

Builder-fee preparation is testnet-only and disabled; user cap comparison is not an actual native approval or proof of a protocol maximum. The first experiment omits builder fees. Actual quote fees, eligibility, partial-fill recipient attribution and claims remain unverified; mainnet HIP-4 builder compatibility is not inferred. No revenue is claimed.

## First transaction and acceptance recommendation

The [plan](native-testnet-plan.md) proposes testnet outcome 11074 side 0 (`template:Yes`), asset 100110740, a single ALO buy at 0.1 for 100 units (maximum 10 USDC) followed by cancellation, zero builder fee, proposed maximum native fee 0.01 USDC subject to verification, and no EVM gas or funding/bridge action. Owner remains `MAINTAINER_TESTNET_OWNER_ADDRESS` by explicit maintainer instruction. Fresh metadata/lifecycle, official executable rules, wallet/fee assurance, a reviewed public testnet transport and exact UTC authorization window must close first. If the candidate market or caps are unsuitable, abort and re-present a new envelope.

**Recommendation: CONDITIONALLY ACCEPTED for the offline native execution checkpoint.** Payload/signature compatibility, durable fixture dispatch/reconciliation, failure injection, read admission and UI preparation are implemented and independently tested. Public trading is not ready to enable until the listed protocol/account/authorization gates close. No additional general approval is needed to continue ordinary read-only research or reversible local verification; the next financial step requires the completed concrete plan and explicit transaction authorization.
