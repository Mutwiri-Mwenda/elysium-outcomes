AGENTS.md
1. Project
- Kataret (kataret.xyz): fully onchain predictions mirroring Hyperliquid HIP-4 outcomes on Elysium.
- Elysium first; Hyperliquid where Elysium functionality is unavailable or unverified.
- Native liquidity, ownership and settlement only. No custodial accounts, synthetic assets or independent liquidity pools.
- Repository: github.com/Mutwiri-Mwenda/elysium-outcomes
2. Current state
- Tracks A–J done at the engineering level. Track J added Elysium RPC infrastructure, capability-aware routing and provider provenance.
- Native Elysium HIP-4 precompile functionality is UNVERIFIED. Never remove these restrictions or fabricate native functionality.
- Read docs/integration/track-j-native-elysium-integration.md and docs/research/elysium-hip4-compatibility.md.
- Track K/L readiness and limitations: docs/integration/track-k-trading-readiness.md, docs/integration/track-l-production-readiness.md.
3. Hard limits (always apply)
- No signatures, orders, cancellations, funding, agent registration, deploys, paid resources, account creation or credit redemption unless the owner explicitly authorizes the action in that session.
- Never edit config/native-testnet.pending.json or any approval flag or limit.
- No floating-point arithmetic for financial decisions.
- Never fabricate order history, cost basis, P&L or native functionality.
- Never persist wallet signatures or request private keys or seed phrases.
- Never auto-resubmit an ambiguous order. Never switch providers after authorization. A cancellation acknowledgement is not final cancellation.
- Public mainnet execution stays disabled. Production is read-only, enforced server-side.
- Preserve existing behavior, visual identity and test assertions.
4. Architecture map
Component	Path
HIP-4 SDK	sdk/hip4/
Elysium RPC	internal/elysium/
Authorization	internal/hyperliquid/authorization.go
Execution intent and journal	internal/execution/intent.go, internal/execution/journal.go
Hyperliquid adapter	internal/hyperliquid/adapter.go
Reconciliation	internal/hyperliquid/reconcile.go
Capability registry and routing	internal/capabilities/registry.go, internal/capabilities/routing.go
Backend	cmd/outcomes-api/
Wallet	frontend/src/components/wallet.tsx
Trading terminal	frontend/src/app/markets/[id]/page.tsx, frontend/src/components/order-draft.tsx, frontend/src/lib/terminal-math.ts
Portfolio and session orders	frontend/src/app/portfolio/page.tsx, frontend/src/components/session-orders.tsx
Storage	internal/markethistory/store.go, internal/execution/journal.go, cmd/outcomes-api/intelligence.go
Streaming	sdk/hip4/market_stream.go, cmd/outcomes-api/market_stream.go, frontend/src/lib/market-stream.ts, frontend/src/lib/use-market-stream.ts
Public server boundary	cmd/outcomes-api/public.go, Dockerfile
Architecture decisions	docs/adr/
Deployment documentation	docs/deployment/
CI	.github/workflows/hip4-go.yml
5. Dev
- Go 1.26.12; Node/npm, Python 3 and curl.
- Backend: 127.0.0.1:8095; frontend: 127.0.0.1:3106.
- Check both ports are free. Never kill existing processes. The startup script checks ports and stops only its own processes.
- Run from repository root; do not pass an approval plan.
API_PORT=8095 WEB_PORT=3106 ./scripts/start-local.sh upstream
# Historical fixture mode (use instead of upstream for browser regressions):
API_PORT=8095 WEB_PORT=3106 ./scripts/start-local.sh fixture
Go verification from root:
go test ./...
go test -race ./...
go vet ./...
go build ./...
go mod verify
go run ./tools/check-sdk-docs
python3 tools/track-c/validate_registry.py
python3 -m unittest discover -s tools/track-c -p 'test_*.py'
Frontend verification from root:
cd frontend
npm ci --ignore-scripts
npm run typecheck
OUTCOMES_API_URL=http://127.0.0.1:8095 npm run build
Browser regressions: start fixture mode first; run in a separate terminal from root with Chrome available. Do not use live funds or real wallet signatures.
cd frontend
export BASE_URL=http://127.0.0.1:3106
npm run verify:integration
npm run verify:capabilities
npm run verify:elysium
npm run verify:native
npm run verify:wallet
npm run verify:orders
npm run verify:testnet
npm run verify:stream
npm run verify:terminal
npm run verify:ghi
npm run verify:semantics
npm run verify:typography
npm run verify:interactions
npm run verify:browser
npm run verify:accessibility
- Use .github/workflows/hip4-go.yml for controlled browser harnesses and container checks.
- Stop only the application processes started for the current task before switching modes.
6. Git
- Use dedicated worktrees under /private/tmp. Never modify other worktrees.
- Inspect branch, HEAD and working tree before editing.
- Make logical commits limited to the assigned task.
- Draft PRs only. Never merge.
7. Conventions
- Report actual results, failures and blockers honestly.
- Distinguish verified, reported and unverified capabilities.
- Distinguish fixtures from live observations and HTTP reports from authenticated proofs.
- Trading readiness is not live trading; production readiness is not deployment.
- Verify official interfaces, addresses and units before implementing native operations.
- Preserve provenance and original observation timestamps.

## Token efficiency

- Minimize token usage without compromising correctness or safety.
- Inspect only files relevant to the task.
- Avoid repeated file reads, redundant searches and unnecessary tool calls.
- Reuse existing code, research and documentation.
- Prefer targeted tests during development.
- Avoid verbose explanations and unnecessary documentation.
- Keep delivery reports concise: changes, tests, blockers and commit SHA.
- Do not expand scope beyond the assigned task.
