# Track A/B/C manual-testing integration

## Running application

From this branch's checkout, run one command:

```sh
./scripts/start-local.sh
```

In the delivered local worktree:

```sh
cd /private/tmp/elysium-abc-integration && ./scripts/start-local.sh
```

Open **http://127.0.0.1:3000**. The Go API is **http://127.0.0.1:8080**. The script installs locked frontend dependencies with lifecycle scripts disabled, builds both applications, checks both ports before and after building, waits for readiness and owns only the two processes it starts. It refuses occupied ports and never kills an existing listener. Ctrl+C stops its own processes; allow graceful shutdown to finish before restarting. Runtime logs and binary are private, ignored files in `.local/`. Requirements: the Go version selected by go.mod, Node/npm compatible with the lockfile (CI uses Node 23.11.0), Python 3, curl and internet access for uncached dependencies. Chrome is needed for browser verification.

Default mode is **fixture**: historical captures, including 322 mainnet definitions and selected books, balances and settlements. Uncaptured accounts/books can return unavailable or empty states. Use the captured-account button on Portfolio for a repeatable result. A Solana Phantom public address is not a native HyperCore EVM owner address; no wallet connection or signature is required for this application.

Stop the script, then use `./scripts/start-local.sh upstream` for actual Hyperliquid information reads. This changes data sources for the same application and ports; it never enables execution. Network switching remains available in both modes. HTTP observations and retrieval times are disclosed; caching does not imply current market freshness or cryptographic settlement authentication.

## Source ancestry and reconciliation

Fetched remote branches before integration; neither supplied checkpoint had subsequent commits. Created `integration/track-a-track-b-track-c` in a new worktree, starting at A/B `20c5dada73515ee9bbbba4978beaa361ecc258a1`, then merged C `6db0889ac256cab6af975526f2cc471a48b65702` with a two-parent merge. Integration implementation commit: `72e9fd48e8e78d23c8d9974262715be0b0d11d19`. Both checkpoints are ancestors. Existing A/B, C and dirty main worktrees are preserved; main is not merged or modified by this integration.

Five overlapping files required explicit resolution:

| Area | Combined behavior |
| --- | --- |
| API main | A/B canonical routing, JSON validation and graceful lifecycle; C capability endpoint, provenance and sanitized source errors |
| API controls | One C operations/cache/admission layer, wrapped by the A/B lifecycle interface; no duplicate limiter or semaphore |
| Frontend API client | A/B same-origin restriction and network isolation; C typed capabilities and provenance |
| Frontend shell | Existing visual shell with C network-qualified source/capability disclosures; duplicate status query removed |
| package scripts and CI | All six browser suites, A/B SDK documentation checks and Go checks, plus independent C signing-vector regeneration and registry checks |

The workflow, API main, frontend API client, shell and package.json were the five Git conflicts. Additional server/operations consolidation keeps both sets of tests. Health and readiness return JSON, with unchanged status semantics. Request bounds precede query parsing. C structured logging is enabled at startup. New SDK public declarations are documented without relaxing the documentation checker. The A/B historical-provenance assertion now checks C's explicit historical/current-freshness disclosure.

The `internal/execution`, `internal/hyperliquid`, and `internal/capabilities` trees are byte-identical to Track C, including their failure tests, journal and official vectors. The existing frontend styling/design is preserved with Track C's additive draft and disclosure UI.

## Verification

All existing tests were retained. Local results:

- `go build ./...`, `go test ./...`, `go test -race -count=1 ./...`, `go vet ./...`, `go mod verify`, gofmt and `go run ./tools/check-sdk-docs`: passed.
- `go test -coverprofile=... ./...`: passed; SDK 92.9%, transport 98.5%, native adapter 81.2%, execution 74.5%, capabilities 100%, API 70.0% statement coverage. Example programs both ran successfully.
- Eight official-reference signing vectors independently regenerated with the pinned Python reference and exactly compared to the Go fixtures. No real account or signature requested.
- Registry validator: all 38 network/operation entries valid; five registry failure tests passed.
- Five-second fuzz campaigns passed for native responses, lifecycle invariants, outcome encoding and order-book decoding. All other existing fuzz seeds ran with the Go suite.
- `govulncheck`: no vulnerabilities found. Locked npm installation: zero reported vulnerabilities.
- Frontend typecheck and production webpack build passed.
- `verify:integration`, `verify:capabilities`, `verify:native`, `verify:interactions`, `verify:browser`, `verify:accessibility`: all passed. Browser coverage includes all four primary pages at 375, 390, 768, 1024, 1440 and 1920 pixels, loading/empty/error states, filters/search, both sides/networks, public account input, captured balances, settlements, exact draft arithmetic beyond JavaScript's safe integer range, authorization preview, invalid input, failed capabilities, network/cache isolation, and zero wallet requests/API writes. Axe reported zero violations on the four primary pages; this is automated coverage, not a claim of complete WCAG certification.
- Occupied-port refusal verified without stopping the running application. Both fixture and upstream startup modes were exercised through the single script.
- Actual live information reads returned 298 mainnet and 713 testnet markets at the recorded observation time. Chrome verified both networks, provenance and disabled execution. Counts are observations, not fixed expectations.

Evidence: [coverage log](../../experiments/integration-track-abc/go-coverage.txt), [vulnerability scan](../../experiments/integration-track-abc/govulncheck.txt), [live reads](../../experiments/integration-track-abc/upstream.json), [browser measurements](../../experiments/integration-track-abc/browser/browser-results.json), [accessibility results](../../experiments/integration-track-abc/browser/accessibility.json).

Screenshots: [landing desktop](../../experiments/integration-track-abc/browser/landing-1440.png), [landing mobile](../../experiments/integration-track-abc/browser/landing-390.png), [market and draft](../../experiments/integration-track-abc/browser/detail-1440.png), [authorization preview](../../experiments/integration-track-abc/browser/authorization-preview-1440.png), [live mainnet](../../experiments/integration-track-abc/browser/live-mainnet-1440.png), [live testnet](../../experiments/integration-track-abc/browser/live-testnet-1440.png). All responsive screenshots and state captures are in that directory.

## Review and CI

[Review PR #4](https://github.com/Mutwiri-Mwenda/elysium-outcomes/pull/4), targeting main, remains unmerged. [Implementation CI run](https://github.com/Mutwiri-Mwenda/elysium-outcomes/actions/runs/50000537629) passed all three jobs: Go/SDK/race, frontend/browser/accessibility, independent signing vectors. Subsequent evidence-only commits retain these runtime sources; inspect PR checks for the latest-head run.

## Safety and remaining limitations

Public financial execution stays disabled on mainnet and testnet. The application has no write/signing/submission endpoint, connected signer, agent registration or live trading switch. Drafts and authorization previews are local, exact decimal calculations; they do not establish spendability or validate unverified venue tick/lot/minimum constraints. No actual transaction or wallet signature was requested or submitted.

Elysium remains the intended preferred application/execution layer. Its required interfaces and deployment details remain unverified; verified information reads fall back to Hyperliquid. The native adapter remains offline/loopback-test-only and fail-closed. Durable journal, reserved nonce binding, ambiguous-outcome reconciliation, cancellation/fill races, fee disablement and failure tests are preserved. Neither provider's financial writes are activated.

The public owner in the future transaction plan remains `MAINTAINER_TESTNET_OWNER_ADDRESS`. A maintainer-supplied dedicated testnet EOA and separate future authorization would be required before any testnet transaction work. No address was generated or assumed.

This is a single-process localhost acceptance application, not a production service: limits/cache are process-local, current market liquidity and historical capture availability vary, and deployment, independent security review, verified Elysium support, native executable constraints, fee policy, repository license selection and production operational work remain outside this integration.
