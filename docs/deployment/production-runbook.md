# Kataret public read service

This is a proposed deployment. No hosting accounts, production DNS or public streams were tested. Use a separately authorized release window.

1. Check out the reviewed commit. Run `sh scripts/container-kl.sh` with Docker and port 8095 free. This builds the Dockerfile, exercises the public boundary and checks SIGTERM. Require clean CI and review the image vulnerability report.
2. In Railway create one always-on service from the repository root using Dockerfile. Disable automatic deploys, choose the reviewed SHA manually and leave start command empty. Use one replica, 1 CPU and at least 512 MiB RAM initially. Set health check /readyz, allow 30 seconds to drain and disable sleeping. Mount an empty private volume at /data writable by UID/GID 10001. Verify ownership with the provider before first boot. Never run the API as root to repair permissions. Use the platform PORT. Check logs and readiness before exposing traffic.
3. Add api.kataret.xyz as a custom domain to that service. At the registrar or Cloudflare create the exact CNAME and any ownership TXT records Railway displays. Start DNS-only. Confirm the issued certificate and hostname with `curl -fsSv https://api.kataret.xyz/readyz`. Check /healthz separately.
4. Import frontend/ as the Vercel project root with Next.js preset, npm ci --ignore-scripts and npm run build. Set OUTCOMES_API_URL=https://api.kataret.xyz at build time. Disable automatic Git deployments and production promotion. Build a private preview from the same SHA, inspect the /api rewrite and CSP in Chrome and test wallets with mocks. Attach kataret.xyz using the exact apex A/ALIAS and verification TXT records Vercel gives you. Preserve MX and other unrelated records. Verify HTTPS for both names before manual promotion.
5. Check /api/capabilities on both origins and networks for disabled execution and direct Hyperliquid attribution. Expect 404 on backend /metrics, /api/testnet/session and /api/rpc. Empty POST /api/status must return 405. Check /markets, an active book, history, /liquidity, /portfolio and /protocol-status. Never send a signed payload. Confirm research GET works and paid POST fails.
6. Substitute an active outcome ID in `curl -N --max-time 960 'https://kataret.xyz/api/markets/ID/book/0/stream?network=mainnet'`. Repeat directly on api.kataret.xyz. Compare time to first event, periodic updates and source timestamps. Observe browser reconnection through at least two proxy cutoffs, close tabs and verify SSE capacity returns. Reject any release that buffers events, loses stale warnings or serves cached balances. [Vercel](https://vercel.com/docs/limits) documents a 120-second external proxy limit. [Railway](https://docs.railway.com/networking/public-networking/specs-and-limits) documents 15 minutes active HTTP and five idle. Do not assume either path supports indefinite SSE.
7. On failure remove traffic, roll the frontend back to the prior deployment and stop the sole backend writer. Snapshot data, check schema compatibility and redeploy the prior image digest. Restore a matching snapshot if needed. Repeat smoke tests before routing traffic. Never run two writers against a shared volume.

## Operating estimate

On 19 December 2026 [Vercel Pro](https://vercel.com/pricing) and [Railway Pro](https://docs.railway.com/pricing) imply roughly USD 40/month for one paid frontend seat and one backend subscription before overages. Railway Hobby starts at USD 5 if eligible, bringing that combination to USD 25. Railway volume storage is listed at USD 0.15/GB-month. Apply included credits before estimating excess compute, bandwidth and storage. Domain, tax, backup and third-party services are additional. Confirm plans, region and quotas before committing.

## Release gates for kataret.xyz

Run the offline production origin and CSP check in frontend with
`node --experimental-strip-types --test production.test.mjs`. Run
`go test ./cmd/elysium-streams ./cmd/outcomes-api` from the root.
Review [storage recovery](backup-and-recovery.md) before routing traffic.
Monitor readiness, SSE disconnects, stale source ages, 429/5xx counts, scanner
progress, write failures and free disk through private logs and host metrics.
Stop promotion on a missing mount, a stale scan, or a failed restore drill.

Keep the [Streams receiver](../../cmd/elysium-streams/README.md) off until
the owner confirms entitlement, payload format and a separate TLS ingress.
Mount its private directory separately. Before restart confirm the expected
volume and checkpoint exist. A missing file starts a new index. On a stopped
copy verify checksum, mode 0600, stream identity, last height/hash and transaction
lookups. Preserve nonce state together with blocks. Quarantine conflicts and
investigate gaps before accepting another delivery. Alert on auth failures,
conflicts and stalled delivery. Never log tokens, headers or payloads.
Keep Alchemy RPC fallback and CoinGecko reference prices separate from
Streams. None of these supplies evidence of native fills.
