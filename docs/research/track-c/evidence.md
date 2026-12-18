# Official evidence and deployment verification

Supplemented by [fresh verification](reverification-2026-12-16.md) and the dated experiment directory. In particular, the HIP-4 deployer page is Testnet-only; its builder and question-settlement rules do not independently establish mainnet support. The original observations below are preserved with that scope correction.

Research observed on 16 December 2026 UTC. Page modification dates below are the publisher's visible dates, independently of capture time. Raw response captures, SHA-256 hashes and exact requests are in experiments/track-c and the external review archive. A claim marked documented has no implied transaction verification.

## Official source matrix

| Source | Visible date / network | Material evidence | Verification and limit |
|---|---|---|---|
| https://testnet.elysium.kinetiq.xyz/docs/what-is-elysium | 11 Dec 2026, both networks | Orbit/ArbOS, HyperEVM settlement, HYPE gas, 100ms target and planned read/write upgrade | Captured. Throughput and latency claims remain publisher claims. No load test performed. |
| https://testnet.elysium.kinetiq.xyz/docs/connecting-to-elysium | 9 Nov 2026 | Testnet 99801, mainnet 99901, public and provider endpoints | Both public chain IDs returned expected values through curl. |
| https://testnet.elysium.kinetiq.xyz/docs/hypercore-market-data | 13 Dec 2026 | Order books, account data and derived analytics described. Sequencer-attested, rather than independently proven HyperCore state | Captured. No deployed HIP-4 ABI/address established. |
| https://testnet.elysium.kinetiq.xyz/docs/el1read | Capture date | Requested quickstart redirects to what-is-elysium | HTTP 200 on the final overview is not an interface response. No selectors inferred. |
| https://testnet.elysium.kinetiq.xyz/docs/trading-on-hypercore-from-elysium | 3 Nov 2026 | Keeper, account agent, writer binding, nonce-deduplicated callbacks and future activation | Captured. Published page supplies no callable writer ABI or address. |
| https://testnet.elysium.kinetiq.xyz/docs/contract-addresses | 9 Nov 2026, mainnet | EVM bridge and common contract references | No EL1Read or ElysiumCoreWriter entry in retrieved list. Mainnet bridge entries cannot be reused as testnet writer addresses. |
| https://testnet.elysium.kinetiq.xyz/docs/token-bridging-on-elysium | 11 Dec 2026 | ERC-20 and HYPE bridging routes, metadata and conservation assumptions | Captured. Outcome-token mapping remains unverified. |
| https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/asset-ids | Captured/reviewed 16 Dec, mainnet/testnet | HIP-4 encoding and separate coin/token/asset namespaces | SDK encoding and captures verify examples. No global ID limit invented. |
| https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/exchange-endpoint | Reviewed 16 Dec | Generic signed order and cancellation contracts | Order inventory below. No financial POST performed. |
| https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/signing | Reviewed 16 Dec | Recommends maintained SDK signing and exact serialization compatibility | Independent signing implementation not selected or verified. |
| https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/nonces-and-api-wallets | Reviewed 16 Dec | Nonce and API-agent scope | Network, signer and concurrency ownership need explicit design. |
| https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/tick-and-lot-size | Reviewed 16 Dec | Ordinary spot/perp precision rules depend on asset size decimals | No extrapolation to HIP-4 execution without a verified asset rule. |
| https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint | Reviewed 16 Dec | Native status and account reads | Existing SDK only implements its approved fixed-weight subset. Fills require separate weight safety. |
| https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/hip-4-deployer-actions | Reviewed 16 Dec | HIP-4-specific fee behavior and fraction bounds | Builder fees are documented on both outcome order sides in quote asset, best effort. No test attribution claimed. |
| https://hyperliquid.gitbook.io/hyperliquid-docs/hyperliquid-improvement-proposals-hips/hip-4-outcome-markets | Reviewed 16 Dec | Complementary liquidity and automatic native quote conversion | SDK reports establish observations only. Transaction settlement proof remains pending. |
| https://hyperliquid.gitbook.io/hyperliquid-docs/trading/builder-codes | Reviewed 16 Dec | Main-wallet builder fee approval and fill-based mechanism | General spot-buy exclusion is qualified by the explicit HIP-4-specific page. |

## Deployment inventory

| Environment | Official public RPC | Observed chain ID | Explorer |
|---|---|---|---|
| Elysium testnet | https://testnet-rpc.elysium.kinetiq.xyz | 0x185d9 / 99801 | https://elysium.kinetiq.xyz/testnet-explorer |
| Elysium mainnet | https://rpc.elysium.kinetiq.xyz | 0x1863d / 99901 | https://elysium.kinetiq.xyz/explorer |

The bounded RPC experiment requests chainId, latest/safe/finalized blocks and gas price once per network. Python HTTP returned 403, whereas curl successfully returned JSON-RPC responses at the same official origins. This difference is transport access evidence, not chain downtime. Gas price is a network observation and cannot establish the gas required for an unpublished writer method. Block tags and timestamps do not establish an end-to-end trading finality guarantee.

Precompile code length is deliberately not used as an availability test. Without an official method signature, address, argument units and expected return type, there is no justified EL1Read/HIP-4 eth_call. Historical probes against ordinary HyperEVM addresses remain historical evidence for exactly those requests.

## Interface inventory

| Interface | Verified input/response inventory | Missing execution prerequisite |
|---|---|---|
| EL1Read | Documented categories and block-height/timestamp attestation | Per-network address, ABI, asset encoding acceptance, decimal units, gas limits, return/error format and HIP-4 test vector |
| EL1Write / ElysiumCoreWriter | Bind account/registrar, emit intent, asynchronous keeper execution, callback gas escrow described | Exact ABI, deployment, agent linkage, intent identity, event topics, fee forwarding and HIP-4 activation |
| Hyperliquid order | POST /exchange with action order, asset, buy flag, exact price and size strings, order type, optional 128-bit cloid, nonce and signature | HIP-4-specific tick/lot/minimum validation, official signer integration, user authorization and approved testnet submission |
| Limit order policies | Alo post-only, Ioc unfilled remainder cancellation and Gtc described | Verify selected market policy acceptance. Marketable limit orders need a user price bound. |
| Cancellation | Generic cancel by native oid or cancelByCloid with asset and cloid | Bind request to original owner/provider/network. Cancellation response does not invalidate earlier fills. |
| Reconciliation | Fixed-weight orderStatus candidate plus account/order observations | SDK model and weight review for new reads. Response-dependent user fills have no new admission authorization. |
| Fees | Optional per-order builder address/rate with explicit user cap | Fill-level charged amount and recipient evidence. No fee revenue on mere submission assumed. |

The future execution adapter must use current official signing vectors, preserve canonical field order and optional-field omission, and keep large protocol identifiers exact at its application boundary. The exchange protocol's numeric wire fields require checked conversion under the exact verified accepted range. SDK uint64 storage support alone establishes no signing-number range.

## Reproduction

Run from the Track C repository root with the approved toolchain and public network access.

    SSL_CERT_FILE=/etc/ssl/cert.pem python3 tools/track-c/capture_docs.py --output /tmp/track-c-docs
    python3 tools/track-c/probe_rpc.py --output /tmp/track-c-rpc
    go run ./tools/track-c/observe /tmp/track-c-hyperliquid.json
    python3 tools/track-c/validate_registry.py

Observe performs at most one metadata and one selected book read per Hyperliquid network, with automatic retries disabled. It uses the existing SDK admission controller. Exact raw metadata is preserved. Book JSON is the validated SDK model, rather than a byte-for-byte wire capture. No arbitrary account is queried. Different provider timestamps are independent, so no equal-price assertion is made across networks or across asynchronous snapshots.

## Actual bounded observations

The committed curl RPC records returned latest/safe/finalized blocks and gas prices on both networks. Latest blocks were testnet 36,544,510 and mainnet 25,863,958. Sequential latest-to-finalized timestamp differences were 835 and 1,211 seconds respectively. These are sample differences, not receipt finality guarantees. Block hashes and exact timestamps are retained in rpc-curl.json.

The SDK observation captured 726 testnet and 326 mainnet metadata definitions at the recorded instants. The selected testnet #201150 book had two empty sides. Mainnet #538920 had 11 bid levels and 17 ask levels. These are independent observations rather than fixed market counts or synchronized books. This provides current evidence of empty-book behavior for a valid selected outcome coin without asserting an active lifecycle state.
