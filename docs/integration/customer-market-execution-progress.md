# Customer experience and native execution progress

The application at http://127.0.0.1:3000 keeps its existing visual design, with market-focused landing copy and a dedicated `/protocol-status` page. The historical-data label remains because fixture prices must not look current. Customer landing pages no longer show SDK details, protocol verification essays, a development-status modal or a research-experience footer. Market details retain a short trading availability indicator and a status link. Detailed source provenance remains with books and balances; original market fields remain on individual market details.

## Working additions

- Explicit account connection through EIP-1193, with EIP-6963 discovery and a legacy Ethereum-provider fallback, including Phantom's Ethereum provider. Multiple discovered providers can be selected. Merely opening a page makes no wallet RPC. Clicking Connect requests `eth_requestAccounts` only; there is no signing, transaction, chain-switch or agent-registration RPC.
- Account format and zero-address checks; cancelled, rejected, invalid and late results fail safely. Account changes, chain changes, provider disconnects and local disconnects invalidate prior order reviews. Wallet connection is public account permission, not proof of ownership or financial authorization. Connections are not persisted or silently restored.
- The Portfolio page can explicitly look up the connected public account. This never loads a different wallet automatically or claims that historical fixture balances are current.
- Exact order notional and uint64 asset calculations, canonical decimal serialization, native buy/sell and TIF encoding, and a cryptographically random client order reference. Every pinned official-reference order action matches the frontend serializer byte for byte, including values beyond JavaScript's safe integer range without rounding the asset identifier.
- Order review binds to the selected public account, outcome, network, direction, price, quantity and time in force. Editing any order field clears the review. Wallet and network changes clear the draft. A local JSON download contains `executable: false` and the exact native action JSON; no nonce, typed signing data or signature is generated or exported. This is a prepared draft, not an authorized or submitted order.

The native Go adapter, signing vectors, authorization recovery, fsync journal, ambiguous-outcome reconciliation and all failure tests remain unchanged. No public financial transport is enabled and no prior verification gate was removed. Elysium remains preferred per verified operation; current verified market reads use the Hyperliquid fallback. No unsupported Elysium operation or financial fallback is fabricated.

## Prerequisites addressed and remaining work

| Prerequisite | Result |
| --- | --- |
| Wallet account selection | Implemented, explicit permission and provider selection |
| Exact frontend/native order agreement | Implemented; reference-vector comparisons and uint64-boundary tests |
| Account/network/side/order binding | Implemented; invalidation and stale-response tests |
| Review versus authorization separation | Explicit, non-executable local drafts; connection cannot authorize execution |
| Native payload hashing/signature recovery | Existing Go implementation and eight official-reference vectors preserved |
| Durable native lifecycle | Existing journal, failure handling and reconciliation preserved |
| Outcome-specific executable tick/lot/minimum and collateral availability | Still requires authoritative market-specific verification; never inferred from visible book increments or generic spot rules |
| Signature request and testnet submission | Not enabled; requires all technical gates plus explicit maintainer testnet authorization and the actual dedicated public EOA |
| Elysium writer integration | Current public documentation describes agent registration and a keeper/predeploy lane but does not establish the deployed outcome interface required here; no guessed ABI or agent registration |

The transaction plan still uses `MAINTAINER_TESTNET_OWNER_ADDRESS`. No real owner was generated or assumed, and no wallet signature or transaction was requested. Browser wallet tests use a mocked public account from the existing deterministic reference vectors only.

The Dec 17 primary-source review confirmed the outcome asset formula and native order shape. The generic tick/lot page does not provide the missing market-specific outcome precision/minimum evidence. The Elysium trading page was fetched successfully and still describes the agent/keeper architecture; that description alone cannot activate a provider. HTTP captures of Hyperliquid Markdown were denied with 403 in the shell, while the web reader returned the primary documentation; both access paths are recorded honestly in [source observations](../../experiments/customer-market/protocol-sources.json).

Primary references: [Hyperliquid asset IDs](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/asset-ids), [tick and lot rules](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/tick-and-lot-size), [outcome markets](https://hyperliquid.gitbook.io/hyperliquid-docs/hyperliquid-improvement-proposals-hips/hip-4-outcome-markets), [Elysium trading](https://testnet.elysium.kinetiq.xyz/docs/trading-on-hypercore-from-elysium), [EIP-1193](https://eips.ethereum.org/EIPS/eip-1193), [EIP-6963](https://eips.ethereum.org/EIPS/eip-6963).

## Verification and local startup

Use `./scripts/start-local.sh` for fixture mode or `./scripts/start-local.sh upstream` for live read-only data. The startup port probe now permits closed sockets in TIME_WAIT, matching server restart behavior, while still rejecting active listeners without stopping them.

The frontend production build and typecheck pass. Existing Go and race suites and SDK documentation checks pass. Two native-order unit tests cover all official order actions, canonical decimals, invalid amounts, exact large values and uint64 overflow. New wallet/browser coverage verifies explicit consent, declined/invalid account results, local cancellation, late response isolation, account and chain changes, non-executable draft export, zero signature/transaction methods and zero API writes. Existing native, capability, integration and interaction suites remain enabled. Responsive and accessibility evidence is recorded under `experiments/customer-market/browser`.
