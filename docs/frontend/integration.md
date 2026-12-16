# Track B application integration

The isolated Track A/B integration baseline and current operational/run instructions are documented in [application-baseline.md](../backend/application-baseline.md). This original Track B handoff is retained as history; it is not a claim that the integration PR has merged into main.

The isolated Track B branch starts from backend commit 4a75a85. Track A's draft PR #1 remains an integration dependency. The Go SDK files are inherited without edits. A minimal application API lives in cmd/outcomes-api and calls only exported SDK reads and arithmetic helpers.

Run from the repository root with Go 1.26.12.

    go run ./cmd/outcomes-api
    cd frontend
    npm ci
    npm run build -- --webpack
    npm start

The Go API listens on 127.0.0.1:8080 and Next.js on 127.0.0.1:3000. OUTCOMES_API_URL configures the build-time Next rewrite destination. The default Go mode is fixture. Passing -mode upstream selects official SDK origins. Fixture requests are served from checked-in historical files through a localhost transport and the canonical SDK admission pipeline. Mode and source network are returned with every observation. Fixture capture retrieval time is unknown and stays null. Upstream observations carry local retrieval time. Historical observations remain distinct and are never represented as a synchronized live portfolio.

| Application endpoint | SDK contract |
|---|---|
| GET /api/status | Server data mode and execution status |
| GET /api/markets?network=mainnet | OutcomeMeta, QuestionLinks and FindQuestion |
| GET /api/markets/{id}/book/{side}?network=mainnet | EncodeOutcome, OutcomeOrderBook, BestBid/Ask, Midpoint, AbsoluteSpread, RelativeSpread, Depth |
| GET /api/markets/{id}/settlement?network=mainnet | OutcomeSettlement and Complement |
| GET /api/balances/{address}?network=mainnet | SpotBalances and OutcomeSide |

All JavaScript-facing identifiers, timestamps, counts and financial values are strings. Quote metadata and token indices preserve omitted/null/value states. Zod validates response envelopes at runtime. Invalid networks, addresses and side identifiers fail locally. SDK contexts, shared limiter ownership, deadlines and bounded response bodies are retained. The application API uses timeouts and forwards a sanitized failure message.

Display titles derive only recognized price-template fields and preserve original names, descriptions and side labels nearby. Categories are local navigation heuristics based on explicit price/sports fields. Unknown templates remain in Other. The API fetches full metadata on demand, while only the selected detail side requests a book. No browser calls a Hyperliquid origin directly.

## Capability boundaries

Historical metadata, original labels, grouped references, both captured order books, exact single-side metrics, public account balances and settlement lookup are supported. Uncaptured fixture books and reports show an error or absent response rather than substitute data. Report fractions remain unauthenticated Hyperliquid HTTP observations. Settlement reports cannot establish Elysium execution. Live recent trades, history charts, signing, deposits, withdrawals, order submission and redemption remain unavailable.

Before a public upstream deployment, add an application-level metadata cache, egress-wide abuse controls, operational monitoring and a deliberate source freshness policy. Current client caching deduplicates within a browser and the SDK coordinates one server process. Neither provides distributed service admission.
