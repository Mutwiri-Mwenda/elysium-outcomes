# Track P — Portfolio and risk

The portfolio reads a submitted public address. The connected wallet is an optional address shortcut. Session orders appear only for the matching wallet. Public execution and EL1Write remain disabled. Codex blockchain integration is deferred.

## Sources and isolation

- GET `/api/balances/{owner}` discovers native spot and HIP-4 balances on Hyperliquid. The token `+{10 × outcome + side}` maps to the book coin with the same digits prefixed by `#`. Unheld = total − hold when 0 ≤ hold ≤ total. This does not guarantee spendability. Missing rows stay missing.
- GET `/api/balances/{owner}/orders` and `/fills` use the direct openOrders and userFills reads on demand. Only decoded HIP-4 rows appear. IDs travel as decimal strings. Populated EL1Read order and fill pages remain unverified and gated. A fill request reserves 121 weight units per attempt within the shared 1,000-unit allowance. Recent fills cover at most 2,000 records across assets. Resting orders and fills cannot reconstruct cancellations or a lifetime journal.
- Account requests use no-store responses, network and owner checks, scoped query keys and abort signals. The owner field binds the request, without authenticating the provider. Activity also checks the response kind. HTTP retrieval time is distinct from source time.
- Existing testnet routing prefers runtime-verified EL1Read book, individual balance and outcome status previews with the server's live pin checks. Unavailable previews fall back to Hyperliquid. A native book requires an independently read native balance in the same epoch matching the discovered token, quantity, hold and entry notional. A disagreement excludes the mark. Pins may differ. Mainnet uses direct reads.
- Marks require account retrieval, book retrieval, book time and any native balance pin within 30 seconds of the browser clock. Future times fail closed. Refresh renews the account, prices, metadata, selected settlement and visible activity. Stale snapshots retain historical quantities. Fixture mode never infers current prices or activity.

## Calculations

The frontend uses exact BigInt rational arithmetic. Percentages round half-even to two decimal places for display. SVG geometry uses display numbers.

- Midpoint value = total shares × (best bid + best ask) / 2. Require valid two-sided uncrossed USDC books. Separately, estimated gross proceeds sum bid price × matched quantity from highest bid down for unheld shares. Remaining quantity indicates depth risk. Quotes can change, overlap or omit deeper levels. No fees or execution guarantees apply to this estimate.
- Three workers inspect at most the first 24 positive positions. The marked subtotal shows coverage. Capital = reported USDC token 0 total + marked subtotal only with complete coverage and valid cash. Allocation = marked subtotal / positive capital. Other spot assets are excluded.
- Market and category charts group gross shares or marked USDC. Concentration = largest group / selected total. Value weights cover priced holdings only. Share counts ignore price. Opposite sides are not netted. No returns or historical equity curve are inferred.
- Load recent fills to reconcile a reported position. Require unique trade IDs, distinct timestamps, flat initial inventory, continuous pre-fill quantities, USDC fees, and final inventory and entry notional matching the balance. Purchases add price × quantity to basis and must report zero closed P&L. Full sales must report proceeds − basis. Realized P&L sums those sales less entry and exit fees. Unrealized P&L = mark − open basis − open fees. Partial sales, ambiguous records or missing evidence suppress P&L. Closed positions require an explicit zero balance row. Results cover the reconciled window only.
- For one holding of quantity q and side 0 fraction f in [0,1], hypothetical gross payout is q × f for side 0 or q × (1 − f) for side 1. A reported amount requires matching identity, fresh observations, complementary fractions and known quote. Status 3 means **settled, payout unavailable**. Observed settled markets lose their marks. Settlement checks follow the selected holding. Reports do not establish receipt of funds.

## Verification

Run the fixture stack per AGENTS.md. From frontend run `npm run verify:ghi` and `BASE_URL=http://127.0.0.1:3106 npm run verify:portfolio`. The latter captures desktop, tablet and mobile fixture screenshots in ARTIFACT_DIR and runs keyboard, overflow and axe checks. Separate intercepted responses test native provenance, settlement, cost basis and wrong-owner rejection. They provide no live capability evidence.
