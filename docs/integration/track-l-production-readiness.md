# Production readiness

Reviewed deployment/production at 31e5b5c without changing it. Retained multi-stage static Go build, CA trust, non-root execution and PORT support. The public build rejects CLI overrides and never opens a testnet journal or configures paid research. It allows bodyless GET reads only. The prior runtime exposed high severity Alpine package findings in CI. The replacement scratch image contains only the API, certificate bundle and data directory. Local checks exercised a read-only filesystem, 512 MiB, one CPU, private volume, disabled financial routes, readiness and SIGTERM. See scripts/container-kl.sh and experiments/track-kl.

Local Next production rewrites delivered fresh Hyperliquid testnet SSE for #110741. The captured stream was intentionally time-limited. Existing shared workers, 16 SSE slots, write deadlines, cached observations, stream reconnection and scanner remain in place. The local fixture suite covered 24 standard views and six accessibility routes. The public browser captures cover markets, liquidity, portfolio and protocol status at 390 and 1440 pixels. No public CDN or provider account was exercised.

The internal RPC allowlist now accepts only canonical numeric block pins, hash-only transaction lists, exact 20-byte addresses and calls with just to and data (4–4096 bytes). No state overrides or generic RPC routes. Track J archives remain intact. A targeted text scan for bearer headers, private key delimiters and Set-Cookie found no matches. Keep bulky screenshots out of the image and retain future full runs as CI artifacts.

## Vendor review

| Official source | Scope and qualification |
|---|---|
| [Alchemy](https://www.alchemy.com/docs/reference/elysium-api-faq) and [testnet](https://www.alchemy.com/rpc/elysium-testnet) | Elysium EVM RPC, API key and HTTPS/WSS testnet endpoints documented. Check method and compute-unit budgets per plan. |
| [QuickNode](https://www.quicknode.com/blog/quicknode-now-supports-elysium-mainnet) | Mainnet RPC announced. Confirm tokenized endpoint, WebSocket subscriptions, method credits and testnet separately. |
| [Codex](https://docs.codex.io/llms.txt) | GraphQL queries and WebSocket subscriptions with Authorization key. Verify network catalogue, query cost and subscription caps. |
| [CoinGecko](https://docs.coingecko.com/docs/errors-and-rate-limits) | Market API with plan-specific keys and per-minute limits including failed requests. Confirm streaming entitlement and indexed assets. |

No vendor-specific quota was measured. Codex and CoinGecko Elysium coverage and all native HIP-4 support remain unverified. Before onboarding, test chain ID, block number, pinned header, code and ArbSys call separately and record rate-limit responses. Keep credentials server-side and never infer HyperCore orders from EVM indexing.

See [runbook](../deployment/production-runbook.md), [environment](../deployment/environment-variables.md), [recovery](../deployment/backup-and-recovery.md) and [security](../deployment/security-checklist.md).
