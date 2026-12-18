# Verification checkpoint

Branch: `track-c/protocol-verification`. Base: `15a6d721cdcd555c88176b15e620d79adbf7eccf`. The resulting commit SHA is provided by Git history and the handoff. No main merge, contract deployment or financial transaction occurred.

## Changes and capabilities

The continuation updates the Track C index, summary, capability/revenue/evidence matrices and registry, adds a re-verification report and bounded documentation archive tool, and retains dated RPC, SDK and source artifacts under `experiments/track-c/reverification-2026-12-16/`. The research README points to current gates while preserving historical assessments.

No application capability was implemented or enabled. Existing market reads select Hyperliquid through the inherited SDK; Elysium remains preferred upon per-operation verification. Both execution providers remain disabled. Mainnet builder compatibility is now explicitly Unverified. Native owner accounts and native settlement remain the architectural proposal, without a bridge or payout contract.

## Tests and checks executed

| Command | Result and practical limit |
| --- | --- |
| `git ls-remote --heads origin` then `git fetch origin` | Verified four branch tips and obtained history; no merge |
| `git merge-base --is-ancestor origin/track-a/hip4-market-data HEAD` | Passed |
| `git merge-base --is-ancestor origin/track-b/frontend HEAD` | Passed |
| `go test ./...` | Passed all tested Go packages; observe tool has no tests |
| `go test -race ./...` | Passed all tested Go packages |
| `python3 -m unittest discover -s tools/track-c -p 'test_*.py'` | All 5 adversarial registry tests passed |
| `python3 tools/track-c/validate_registry.py` | 38 per-network entries validated; financial writes disabled |
| `git diff --check` | Passed before commit |

The initial Go run was blocked by sandbox access to the Go build cache; the approved rerun passed. No frontend source changed, and browser/accessibility checks were not rerun. No signing or execution tests are represented by these read-only regressions. The new source-capture utility was exercised against its fixed source list; failures are preserved explicitly in its manifest.

## Reproducible experiments

Run from the isolated worktree root. Use a new output directory to preserve previous observations. Public network access and the system TLS trust bundle are required.

```sh
python3 tools/track-c/probe_rpc.py --output /tmp/track-c-rpc-refresh
SSL_CERT_FILE=/etc/ssl/cert.pem python3 tools/track-c/capture_docs.py --output /tmp/track-c-docs-refresh
SSL_CERT_FILE=/etc/ssl/cert.pem python3 tools/track-c/capture_execution_sources.py --output /tmp/track-c-protocol-refresh
go run ./tools/track-c/observe /tmp/track-c-hyperliquid-refresh.json
```

Expected/actual RPC behavior and response limits are in the continuation report. The SDK refresh returned metadata and books on both Hyperliquid networks without errors. Testnet `#201150` had empty sides; mainnet `#538920` had levels. These observations do not prove tradability, ownership changes or settlement credits. The original captures remain unchanged.

Elysium source capture succeeded for all six supplied URLs. The quickstart's final URL is the overview. The extra archive captured the contract inventory and organizer-linked guide; Python HTTP received 403 for Hyperliquid and TAIKAI pages. Separate web-tool extracts retain successful protocol research as `protocol/web-execution.json` and `protocol/web-hip4.json`; these are tool-rendered extracts, not origin bytes. No false claim of a successful raw archive is made.

## Security and remaining dependencies

No secrets, signatures, private keys or arbitrary user accounts were used. Financial arithmetic, SDK retries/admission and live recentTrades restrictions are unchanged. A new capability cannot be enabled by this research registry. Existing native accounts and assets are unaffected.

Blocking dependencies are published/activated Elysium HIP-4 interfaces, verified native order precision/signing, maintainer approval of Phase 3 scope, subsequent named-account transaction budgets and authorization, actual fee attribution, native settlement balance evidence, and sponsor/hybrid eligibility confirmation. Missing Elysium support remains operation-specific, not a blanket stop on independent work.

Next action: review ADR 0002 and the five-item Phase 3 scope in the continuation report. This is a concrete implementation approval request under the user's Phase 3 instruction. Financial transactions, agent enrollment, deployments, bridging and main integration require separate explicit approvals.
