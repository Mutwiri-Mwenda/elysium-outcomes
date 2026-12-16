# Track A and Track B integration report

Date: 16 December 2026. Integration branch: `integration/track-a-track-b`. Implementation commit: `4fecd8980385cc90915e38804c1a8e70946e32a9`. Review PR: [#3 — Integrate Track A SDK and Track B application baseline](https://github.com/Mutwiri-Mwenda/elysium-outcomes/pull/3). Any subsequent evidence-only commit is identified in Git history and the final handoff. This report covers the combined read-only application, not financial execution or a merge into main.

## Repository and ancestry

| Ref | Verified source commit |
| --- | --- |
| Latest main / integration base | `dc1451d506100c116bafd56a0a3c853401547113` |
| Track A SDK | `4a75a85d47c25461b5163aa7498d2256a602024a` |
| Track B frontend/API | `b08aa08df6ddbefcbe8c4068cebf5275774217af` |
| Integration merge | `41b68be7dc6fe821ec58265d7f2d3fe4da3d0a44` |

`git fetch origin` confirmed no newer A/B/main tips at the start. Track A is already an ancestor of Track B, so a non-fast-forward merge of Track B into a new branch from latest main preserves both histories without cherry-picking or duplicate copies. `git merge-base --is-ancestor` checks for A and B pass. The merge had **no conflicts** and required no conflict resolution.

The original `/Users/mac/elysium-outcomes` checkout remains on main with its existing modified research, untracked source copies and `backend` shortcut. None were staged, discarded or overwritten. Integration is isolated in `/private/tmp/elysium-ab-integration`. The separate `track-c/protocol-verification` worktree and commits remain intact; they are not dependencies of this baseline. Existing PRs [#1](https://github.com/Mutwiri-Mwenda/elysium-outcomes/pull/1) (Track A, draft) and [#2](https://github.com/Mutwiri-Mwenda/elysium-outcomes/pull/2) (Track B) were inspected and left open. The new combined PR requires maintainer review before merge; no source PR was closed automatically.

Prior source CI evidence: Track A [run 49772522535](https://github.com/Mutwiri-Mwenda/elysium-outcomes/actions/runs/49772522535) and Track B [run 49790876685](https://github.com/Mutwiri-Mwenda/elysium-outcomes/actions/runs/49790876685) succeeded at those source SHAs. Those inherited runs are distinguished from the new integration verification. The integrated implementation passed both [branch CI run 49831196471](https://github.com/Mutwiri-Mwenda/elysium-outcomes/actions/runs/49831196471) and [PR CI run 49831529039](https://github.com/Mutwiri-Mwenda/elysium-outcomes/actions/runs/49831529039): `verify` and `frontend` both succeeded. Exact job IDs are retained in `experiments/integration-track-ab/ci-results.json`.

## Changes and preservation

| Area / files | Integration work |
| --- | --- |
| Inherited SDK, examples, fixtures, research and ADR 0001 | Preserved through ancestry; no SDK runtime statement, arithmetic, weight, retry or transport change |
| `sdk/hip4/*.go` | Added 301 missing public declaration/field comments across 31 files, including configuration, errors, constants, models and methods; clarified aliased transport fields and retry attempt semantics |
| `tools/check-sdk-docs/main.go`, `docs/sdk/track-ab-runtime-tokens.json` | AST documentation audit and optional token-level comparison; all exported declarations/fields documented across 42 production files, matching inherited production tokens |
| `docs/sdk/hip4-interface.md`, `acceptance-audit.md` | Corrected crossed-spread error description; dated follow-up closes the documentation condition while retaining the original audit and license decision |
| `cmd/outcomes-api/main.go`, new `server.go` | Existing SDK-backed API plus liveness/readiness, bounded process ingress/callers, strict query/route validation, HTTP limits, graceful shutdown and disabled execution disclosure |
| `cmd/outcomes-api/server_test.go` | Negative request/admission cases, graceful server drain, exact identifier/raw-label/fixture provenance and sanitized-source failure regression |
| `frontend/src/lib/api.ts`, `components/shell.tsx` | Same-origin API-only read boundary, response network check, network-qualified status query; existing metadata cache remains network-qualified |
| `frontend/next.config.ts`, `.env.example` | Trusted server-side API origin validation and reproducible build-time configuration |
| `frontend/integration.mjs`, existing browser scripts, `package.json` | Focused featured/category/label/cache/provenance/failure regression; configurable isolated `BASE_URL`; responsive/accessibility violations now fail the scripts |
| `.github/workflows/hip4-go.yml` | Integration/main/A/B push and PR checks, Go/doc and frontend/browser jobs on pinned Ubuntu 24.04, browser evidence upload |
| README, backend/frontend documentation, this report and `experiments/integration-track-ab` | Run instructions, explicit operational and Track C boundaries, actual verification outputs and integrated screenshots |

The full main-to-branch diff includes the inherited Track A/B files. Integration-specific changes are obtained with `git diff b08aa08df6ddbefcbe8c4068cebf5275774217af..HEAD`; exact paths are recorded in `experiments/integration-track-ab/files-changed.txt`. The token checker compares non-comment Go tokens with a manifest generated from that source SDK. Internal transport source, `go.mod`, `go.sum` and the frontend dependency lockfile are unchanged relative to Track B. No second SDK, frontend, ledger, cache service or financial execution implementation was created.

## Backend verification

Effective toolchains: Go 1.26.12 darwin/arm64, Node 23.11.0, npm 10.9.2 and installed Next.js 16.5.2; Python 3.14.2 was available for local evidence handling. The integration inherits Track A's already approved Go migration and adds no new toolchain or dependency upgrade. Stable `testing/synctest` uses the default experiment setting.

| Exact command, repository root | Exit / actual result |
| --- | --- |
| `go build ./...` | 0, all packages build |
| `go test ./...` | 0, all tested packages pass |
| `go test -race -count=1 ./...` | 0, all tests rerun; no race reported |
| `go vet ./...` | 0 |
| `go mod verify` | 0, all modules verified |
| `go run ./tools/check-sdk-docs -baseline docs/sdk/track-ab-runtime-tokens.json` | 0, complete public comments and identical production SDK tokens |
| `go doc -all ./sdk/hip4` | 0, public documentation rendered |
| `go run ./examples/hip4-discovery` | 0, fixture-based discovery example |
| `go run ./examples/hip4-market-data` | 0, fixture books/analytics/balances/reports/offline trades example |
| `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` | 0, no known vulnerabilities found |
| `git diff --check` | 0 |

SDK resource bounds, signed crossed spreads, exact arithmetic, typed errors, shared weighted admission, per-attempt retry debits, deadlines and response validation remain unchanged. Live recentTrades remains intentionally restricted; no response-dependent admission bypass was introduced. The application still transmits exact financial values, identifiers and timestamps as strings. New operational tests do not substitute for native protocol execution tests, which are outside this checkpoint.

## Frontend, browser and integration verification

Commands below ran from `frontend/`, against fixture API `127.0.0.1:8183` and production frontend `127.0.0.1:3102`. Existing worktree servers were not reused. These tests exercise actual local Go/Next integration with historical fixtures and explicit browser request interception for negative/synthetic cases; they do not establish current live provider availability.

| Exact command / scope | Exit / actual result |
| --- | --- |
| `npm ci --ignore-scripts` | 0, exact lockfile dependencies installed; install scripts deliberately disabled |
| `npm run typecheck` | 0 |
| `OUTCOMES_API_URL=http://127.0.0.1:8183 npm run build` | 0, optimized production build |
| `BASE_URL=http://127.0.0.1:3102 npm run verify:integration` | 0, all focused integration regressions |
| `BASE_URL=http://127.0.0.1:3102 npm run verify:interactions` | 0, discovery/card view, both side books, both networks, groups, present/absent settlement and invalid-account validation |
| `BASE_URL=http://127.0.0.1:3102 ARTIFACT_DIR=/private/tmp/elysium-ab-integration/experiments/integration-track-ab/browser npm run verify:browser` | 0, 24 page/viewport combinations; zero reported page errors or overflow |
| `BASE_URL=http://127.0.0.1:3102 ARTIFACT_DIR=/private/tmp/elysium-ab-integration/experiments/integration-track-ab/browser npm run verify:accessibility` | 0, four pages with no reported Axe WCAG A/AA violations; dialog Escape and mobile navigation pass |
| `npm audit --json` | 0, no known dependency vulnerabilities reported |

The focused regression deliberately places Sports/Other definitions after the first five candidates, so it catches filtering after truncation. It checks the exact Yes/No display aliases without changing wire labels; unknown labels and original template names remain visible. Mainnet/testnet use deliberately overlapping outcome IDs with distinct data; switching back reuses only the correct network cache and issues one metadata request per network. HTTP failure and wrong-network responses show errors without injecting data into the featured list. Browser instrumentation observes no direct external provider requests and no API writes.

The real fixture application verifies the landing preview, API-backed featured rows, categories and discovery, grouped links, market detail, both order-book sides, exact midpoint/spread/depth, historical settlement/null lookup, native public-account balances, network selection and fixture provenance. Loading, empty and error states were captured. Source names, descriptions and labels remain exact in Go API regression, including an identifier above JavaScript's safe integer limit. The existing visual design is preserved; desktop landing and narrow mobile detail screenshots were inspected.

## Screenshot locations

All screenshots are committed under [experiments/integration-track-ab/browser](../../experiments/integration-track-ab/browser/): landing, markets, detail and portfolio at **375, 390, 768, 1024, 1440 and 1920** CSS pixels, plus `loading.png`, `empty.png` and `error.png`. `browser-results.json` records measures and errors; `accessibility.json` records actual Axe findings. These are screenshots of the integrated fixture application, not trading or deployment evidence. CI also uploads its independent browser captures as `integration-browser` artifacts.

Representative captures: [desktop landing](../../experiments/integration-track-ab/browser/landing-1440.png), [mobile detail](../../experiments/integration-track-ab/browser/detail-375.png), [desktop portfolio](../../experiments/integration-track-ab/browser/portfolio-1440.png).

## Operations, remaining issues and decisions

The complete current configuration and limits are in [application-baseline.md](../backend/application-baseline.md). Health/readiness do not spend upstream capacity. SIGINT/SIGTERM stops readiness/intake and drains active requests for up to 15 seconds. API response errors are sanitized. Headers, deadlines, response bodies, active requests, ingress and SDK admission remain bounded. The global application ingress bucket and SDK admission are process-local.

Remaining deployment work is explicit: bounded metadata caching/coalescing, a source freshness/refresh policy, suitable caller/edge abuse protection, metrics/request correlation and coordinated budgets for multi-process/shared egress deployments. This read-only integration is not a public-production readiness certification. Historical fixture retrieval timestamps are unavailable and remain unknown. Automated accessibility covers sampled pages and is not a complete accessibility certification.

Maintainer decisions: repository license (still absent), release publication/version, integration PR approval/merge timing, treatment of the separate source PRs, and any future deployment topology/public readiness work. No license was chosen and no release tag, merge or deployment was created. A stale ignored editor setting for experimental synctest in the original checkout is not modified; the integrated source and CI use approved Go 1.26.12 defaults.

## Track C boundary and acceptance

The current provider boundary is the Go application's exported HIP-4 SDK reads and exact calculations. Future extensions should reuse metadata/books/balances/report contracts and add operation-specific capability/provenance and independently verified native execution/reconciliation boundaries. Signing, order retries, authorization, nonce ownership and settlement execution must not enter the read retry pipeline. Provider selection remains **Elysium first; Hyperliquid wherever Elysium support is unavailable or unverified**. No speculative EL1Read/EL1Write ABI, selector, deployment, bridge, agent or financial order is introduced here.

Existing Track C work remains on its own branch; later coordinated integration must reconcile shared API lifecycle/provenance, frontend helper and CI changes while preserving both sets of verification and newly documented exports. This checkpoint does not restart or discard Track C.

**Recommendation: ACCEPTED for integration review as a clean, reproducible read-only Track A/B baseline.** Local verification passes and source ancestry is preserved. The combined PR must be reviewed before any merge into main. Licensing/release and public-deployment decisions remain separate maintainer gates.
