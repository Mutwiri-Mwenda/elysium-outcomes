# Kataret frontend

**The future is a market.**

This directory contains Kataret's Next.js frontend, styles, API schemas, package manifest, lockfile and browser verification scripts. The application retains Instrument Sans, Instrument Serif, its existing charcoal/lime palette and responsive layouts.

From the repository root, run `./scripts/start-local.sh`. Kataret opens at http://127.0.0.1:3000 and the Go API listens on http://127.0.0.1:8080. Default browsing uses historical fixtures; use `./scripts/start-local.sh upstream` for live Hyperliquid information reads. The script refuses occupied ports without stopping existing processes.

For separate frontend development, run `npm ci --ignore-scripts`, `npm run build`, then `npm start`, or use `npm run dev`. `/api` requests proxy to the Go backend; `OUTCOMES_API_URL` still selects the trusted API origin at build time.

Elysium and Hyperliquid names are retained for infrastructure and provider identification. The repository, Go module path, API routes and internal compatibility identifiers retain their existing names. The frontend package identity is `kataret-web`; dependencies are unchanged. See the [product identity guide](../docs/product/identity.md).

Financial values and identifiers retain exact text representations. The native testnet flow stays locked behind the existing funding, owner, approval, nonce, signature and reconciliation controls. Rebranding does not authorize financial actions or enable mainnet. See the [native testnet milestone](../docs/integration/native-testnet-trading.md).

With the API and frontend running, the existing verification scripts are `verify:testnet`, `verify:integration`, `verify:capabilities`, `verify:native`, `verify:wallet`, `verify:orders`, `verify:interactions`, `verify:browser` and `verify:accessibility`. Run `npm run typecheck` as well. Set `ARTIFACT_DIR` for browser evidence; browser scripts use the installed Chrome channel.
