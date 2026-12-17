# Revenue and hackathon assessment

Scope correction from [fresh source review](reverification-2026-12-16.md#revenue-and-network-scope): the HIP-4-specific deployer source is marked Testnet-only. Its builder exception is not sufficient evidence of mainnet compatibility. Mainnet builder support is Unverified in the registry; both networks remain disabled. The assessment below is retained as historical research subject to this qualification.

## Revenue selection

| Mechanism | Evidence status | Dependency and financial implications | Current selection |
|---|---|---|---|
| Elysium ecosystem allocation | Officially documented, untested | The overview reserves ecosystem incentives from sequencer revenue. Application eligibility, formula, attribution and enforceable distribution are unpublished in the retrieved evidence. | No revenue guarantee or automatic accrual assumed |
| Hyperliquid builder codes | Officially documented for HIP-4, fill attribution untested | User main-wallet approval establishes a builder cap. The generic builder page describes fee-on-fill behavior and claim requirements. The HIP-4-specific page permits buy-side and sell-side fees in quote asset, with best-effort charging. | Candidate noncustodial mechanism after explicit approval and fee tests |
| Elysium keeper forwarding of builder fields | Unverified | No deployed writer ABI proves it preserves fee recipient, cap or per-order attribution. | Disabled |
| Application contract fee | Not required under proposal | A separate fee contract would add accounting and authorization risk without a demonstrated need. | Deferred |

Builder fees require transparent disclosure before signature, native approval, a verified recipient and order-level cap. Filled quantity, partial fills and actual collected fee must be reconciled from authoritative records. A submitted/rejected order creates no assumed revenue. Approval can be revoked through native mechanisms. Fees and custody remain separate permissions. Builder registration eligibility, account abstraction mode and claim procedure must be checked for the selected environment before activation. A mainnet requirement is not silently imposed on testnet or vice versa.

The generic spot-buy exclusion is superseded for this particular capability by the explicitly documented outcome-order exception. Neither page supplies transaction evidence for this application. [HIP-4 builder behavior](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/hip-4-deployer-actions) · [Builder codes](https://hyperliquid.gitbook.io/hyperliquid-docs/trading/builder-codes) · [Elysium overview](https://testnet.elysium.kinetiq.xyz/docs/what-is-elysium)

## Hackathon

The organizer-linked guide updated 16 December 2026 gives the following UTC schedule and main-track conditions.

| Milestone | UTC |
|---|---|
| Registration opens | 15 Dec 2026 15:00 |
| Registration/team changes close, building begins | 21 Jan 2027 05:00 |
| Submission closes | 5 Feb 2027 04:59 |
| Judging starts | 6 Feb 2027 05:00 |

Main-track entry requires an Elysium deployment and at least one precompile that changes application behavior. Every project must select a sponsor bounty. The guide asks for source/build-window commits, deployment and transaction evidence, a working demo and a video within three minutes. Main-track weights are Delivery 40%, Design Rationale 25%, Usefulness 25% and Intuitiveness 10%. Pre-existing work must be distinguished. Hybrid eligibility is not explicitly guaranteed. [Organizer-linked builder guide](https://storage.googleapis.com/taikai-storage/others/0c6e1f10-f941-11f1-b8a5-e33cb9dba678hackathon.md)

Sponsor selection and the complete legal/eligibility rules require maintainer review. The current server-rendered rules page exposed the event shell but no detailed rules text. A live direct Hyperliquid UI alone supplies no precompile evidence. Do not register, claim incentives or submit on the user's behalf through this research task. [Official event](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/overview) · [Rules](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/rules)

The smallest proposed meaningful Elysium demo is a user-approved order constraint consuming a verified, fresh HIP-4 EL1Read price/depth observation before a verified writer intent. If Elysium writes remain unavailable, a documented Elysium read can still inform a clearly disclosed direct Hyperliquid authorization path, subject to organizer confirmation. No unused or decorative contract is proposed. The demo remains blocked on an actual published/activated precompile interface, safe native order verification, a chosen sponsor requirement, and deployment/transaction approval.

A rendered browser check also exposed the Coingecko bounty brief while the Rules route continued to show only the event shell. The bounty requires a product decision powered by sponsor data. A standalone ticker is insufficient. Adding an unrelated feed solely for eligibility is outside the current product design. The full bounty lineup is scheduled by the building start, so maintainer sponsor selection should use the current published brief. Browser text captures are retained in the review bundle.
