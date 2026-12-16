# Safe implementation, threat model and transaction plan

Implementation update: the maintainer approved the bounded Phase 3 scope after research checkpoint `0996a9f`. [Actual implementation and validation](phase3-implementation.md) now cover capability disclosure, read safeguards and simulated execution recovery. The transaction plan and unimplemented native signing/reconciliation dependencies below remain in force.

## Backend integration proposal

Retain cmd/outcomes-api for supported observations. Add a minimal application capability response only after the registry and routing policy are approved. Registry facts must include network, source documentation, observation date, enabled state and blocker. An absent or unverified provider must remain visibly unavailable.

Read operations need a bounded metadata cache and request coalescing, while account-keyed data requires bounded cardinality and expiration. Preserve cancellation for each waiter without letting one canceled waiter invalidate other readers. Cap concurrent application work and queue length before upstream dispatch. Apply per-source shared SDK admission as well as caller abuse controls. Enforce deadlines and bounded bodies. New fixed-weight order-status readers require canonical SDK integration or a reviewed separate admitted read adapter. Dynamic fills/trades require a safe surcharge bound.

Operational additions should include liveness and readiness as separate checks, request correlation generated without user secrets, structured operation/provider/network/error-class logs, counters for requests/admission/errors and latency, and graceful shutdown that stops intake before draining reads. Readiness verifies configuration and approved capability availability without spamming public upstream endpoints. These are planned corrections to the prototype, not claims about its current production safeguards.

A future execution service must preserve a durable immutable intent before dispatch and avoid logging signatures, private keys or personal registration details. Its records are application execution metadata. Native balances remain authoritative at HyperCore. Single-process local persistence versus multi-instance storage is a deployment decision. Do not add infrastructure until that decision demonstrates a requirement.

## Frontend progression

Keep current routes and design. Add a provider/network disclosure before authorization, controlled wallet connection, native account identity, exact limit price/size input, explicit time-in-force and fee cap, and a final full-order confirmation. Disable submission unless the capability registry, signer, precision and account checks pass. Keep indicative midpoint, quote notional and spendability descriptions separate.

Show pending authorization, dispatch, native acceptance, partial fill, cancellation and unknown recovery states based on actual evidence. Include transaction/oid/cloid details for independent inspection, agent revocation instructions and native venue access. Unknown states must not display a successful trade. Portfolio can add authoritative open-order and fill observations only when their read/admission contracts are implemented. A wallet connection must not silently create an agent, fee approval or fund transfer.

## Threat model and enforcement

| Invariant / threat | Proposed enforcement | Deterministic and testnet evidence required |
|---|---|---|
| 1 Authorization / malicious frontend | Canonical provider-account-network-order binding and explicit signing | Changed asset, amount, direction, expiry or fee invalidates approval |
| 2 No unauthorized custody / key compromise | No backend user keys or trading collateral; verify agent privilege | Attempt unsupported transfer in a safe reviewed authorization test; native revocation |
| 3 Ambiguous writes / replay | Durable dispatch marker, unique cloid, nonce ownership and Unknown state | Drop response after acceptance; restart process; assert zero second submissions |
| 4 Provider consistency / outages | Freeze provider before signature and retain it through cancel/reconcile | E timeout cannot dispatch an H fallback |
| 5 Network identity / wrong chain | Match wallet chain, native account and every observation | Same numerical outcome on two networks remains distinct |
| 6 Exact values / precision | SDK decimal primitives, asset-specific execution validation | Tiny/large coefficients, invalid ticks, bounds and exact string round trips |
| 7 Settlement integrity / stale reports | Native venue payout for native holdings; HTTP reports observational | Report alone cannot trigger a payout or mark balance credit |
| 8 Confirmed versus pending / keeper failure | Native status authority, callback correlation, visible Unknown | L2 inclusion with keeper downtime remains pending |
| 9 Transparent fees / partial-fill charges | Explicit builder recipient/cap; compare actual native fees | Rejected order, partial fill, cap change and revocation |
| 10 Unsupported capabilities / registry tampering | Closed registry state and evidence requirement | Documented-unverified write cannot become enabled |
| 11 Ownership / bridge confusion | Native Core account disclosure; optional HYPE gas separate | Balance snapshots identify account/network and independent access |
| 12 Independent exit / application failure | Native account master control and revocation instructions | Stop application, inspect/cancel via approved native interface |
| Sequencer trust / false attestation | Disclose trust; verify timestamps/heights and failure bounds | Stale/reordered/missing read rejected for onchain constraints |
| Cancellation races / duplicate callback | Native terminal evidence plus monotonic filled quantity | Fill after cancel request; duplicate/out-of-order callback |
| API abuse / denial of service | Bounded caches, queues, concurrency and ingress budgets | Saturated queue, canceled waiters and no permit leak |
| Sensitive data / logs | Sanitize errors, source origins and correlation fields | Redaction cases and malformed response bodies |
| Bridge failure / collateral conservation | Avoid bridge in selected native ownership design | If later required, approve mappings and conservation separately |

Risk remains high for unverified agent permissions, missing execution precision rules, ambiguous submission recovery, unpublished writer interfaces and independent collateral settlement. These gates must close before enabling financial writes. Existing SDK regression/race/decoder tests cover read-only reliability, not the proposed write behaviors.

## Testnet transaction plan requiring explicit approval

Each experiment uses a dedicated funded testnet account controlled by the maintainer. Approval must name the provider, network, market, account, maximum order quantity/notional, limit-price/slippage budget, gas/fee caps, signer responsibility and time window. Setup and revocation must be separately visible.

| Experiment | Steps after approval | Evidence and stop condition |
|---|---|---|
| Wallet/agent authorization | Verify master account and approve only the selected permission | Native approval and revocation status; stop on unexpected scope |
| Resting limit order | One small post-only order with unique cloid | Native open order matches exact account/asset/price/size |
| Cancellation | Cancel that oid/cloid via original provider | Native terminal status; retain any earlier fill |
| Executable order | One bounded IOC against observed testnet liquidity | Native acceptance and fills; stop if min units/fees differ from verified rules |
| Partial fill | Approved controlled-liquidity scenario without market manipulation | Executed, remaining and canceled quantities reconcile exactly |
| Timeout recovery | Inject local response loss after one submission | Original order found without duplicate submission |
| Ownership | Read native before/after balances independently | +token owner, holds and quote quantities match native evidence |
| Builder fee | Explicit main-wallet fee cap and one approved order | Actual charged amount and recipient; best-effort absence remains absence |
| Elysium interaction | Deploy/call only the approved useful intent/read contract | L2 receipt, decoded read timestamps, native action and callback evidence |
| Settlement | Observe an eligible testnet outcome through natural resolution | Native quote credit, exact fraction, denomination and original account |

No real funds, agent registration, order submission, bridge, contract deployment or testnet faucet use is performed by this checkpoint. Deterministic simulations can validate application state transitions before transactions, but they must be labeled simulations and cannot establish protocol compatibility.

## Progressive adoption

| Current fallback | Required Elysium evidence | Migration and rollback |
|---|---|---|
| H discovery/metadata | Official E metadata schema and HIP-4/group coverage | Compare per-network identities and unknown fields; new reads can roll back with provenance |
| H books/prices | Activated EL1Read ABI, units, gas, HIP-4 IDs and freshness | Compare independent timestamps; never force browser reads onchain without a benefit |
| H balances | Owner/account and outcome-token mapping | Cross-network precision and missing-state tests before read routing |
| Candidate H order/cancel | Approved E writer/account/keeper semantics | New authorizations may choose E; existing orders stay H through reconciliation |
| H status/fills | Authoritative E evidence references native oid/cloid and account | Deduplicate callbacks and compare native state; retain original source on ambiguity |
| H settlement observation | Native E read with disclosed attestation and historical behavior | Keep native Core financial settlement, avoid independent payout |
| H builder candidate | E forwarding and fee authorization evidence | New approved orders only; no pending-order fee mutation |

Rollback disables new authorizations on the failing capability and preserves all existing bindings and recovery access. Network upgrades require explicit revalidation, a recorded capability version and regression tests. No complete frontend/backend rewrite is needed.
