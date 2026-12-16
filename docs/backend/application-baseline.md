# Integrated read-only application baseline

This baseline combines Track A `4a75a85d47c25461b5163aa7498d2256a602024a` and Track B `b08aa08df6ddbefcbe8c4068cebf5275774217af`, preserving their ancestry through a merge from latest main `dc1451d506100c116bafd56a0a3c853401547113`. The already existing Track C branch is separate and unchanged by this checkpoint. No financial execution is implemented here.

## Reproducible local configuration

Use the module's Go 1.26.12 with the default `GOEXPERIMENT`, Node 23.11.0 and npm 10.9.2. Historical SDK tests now use stable `testing/synctest`; an old editor setting such as `GOEXPERIMENT=synctest` must not be carried into this checkout. No dependency, lockfile or toolchain version was changed by this integration.

From the repository root:

```sh
go run ./cmd/outcomes-api -addr 127.0.0.1:8183 -mode fixture
```

In another terminal:

```sh
cd frontend
npm ci --ignore-scripts
OUTCOMES_API_URL=http://127.0.0.1:8183 npm run build
npm run start -- --port 3102
```

Open `http://127.0.0.1:3102`. These isolated ports avoid disturbing other worktrees. Defaults remain API 8080 and frontend 3000. `frontend/.env.example` documents the server-side Go origin. It is compiled into Next rewrites at build time: rebuild when changing it. Credentials, non-HTTP(S) schemes, paths, queries and fragments are rejected with a sanitized configuration diagnostic. No `NEXT_PUBLIC_` provider URL is needed. Do not place keys or secrets in API origin configuration.

API flags are `-addr`, `-mode fixture|upstream`, and `-fixtures` (default `experiments/hip4`). Fixture files are historical captures, not live data. Passing `-mode upstream` uses the existing SDK's official configured mainnet/testnet origins; this integration was verified using fixtures and local servers, not live upstream market availability. Each UI source network maps to its own SDK client. No user-supplied upstream origin or financial request is accepted.

## API contract and provider boundary

| Path | Existing SDK boundary / result |
| --- | --- |
| `GET /api/status?network=...` | Network/mode envelope; execution explicitly disabled |
| `GET /api/markets?network=...` | `OutcomeMeta`, `QuestionLinks`, `FindQuestion`; exact string IDs, raw names/descriptions/side labels |
| `GET /api/markets/{id}/book/{side}?network=...` | Checked `EncodeOutcome`, `OutcomeOrderBook` and exact top/midpoint/spread/depth arithmetic |
| `GET /api/markets/{id}/settlement?network=...` | Existing historical settlement report and exact complement; no payout instruction |
| `GET /api/balances/{address}?network=...` | Existing public native spot/outcome balances, not account authorization or spendability |
| `GET /healthz` | Local process liveness; no upstream calls |
| `GET /readyz` | Local initialization/draining readiness; no upstream or financial-readiness assertion |

Network defaults to mainnet; only `mainnet` and `testnet` are accepted. Unknown/duplicate query fields, malformed encodings, noncanonical IDs/sides, extra route components and non-GET methods are rejected before upstream work. Errors remain bounded sanitized application messages; raw provider response bodies and queried account addresses are not logged. Read failures log only the Go error type.

All browser market data travels through same-origin `/api/` routes and the Go API. The frontend read helper rejects non-application paths and mismatched response networks before caching. Featured/discovery metadata use a common network-qualified query key; the status query is also network-qualified. Local categories and display aliases do not modify original metadata. Only exact `template:Yes`/`template:No` side text on template markets receives the Yes/No display alias; unknown labels remain unchanged and original names/labels stay inspectable.

All observation envelopes retain `network`, `mode`, `observedAt` and exact `data`. Historical `observedAt` remains null because original retrieval time is unknown. Upstream retrieval time is recorded after the read; it is not a guarantee of current source freshness. Wire book timestamps and financial quantities remain decimal strings at the application boundary, including identifiers/timestamps above JavaScript's safe integer range. HTTP settlement observations are never authenticated onchain settlement evidence.

## Operational bounds

| Control | Current scope |
| --- | --- |
| HTTP | 16 KiB headers; 5s header read, 10s request read, 20s response write, 60s idle timeout |
| Per-operation deadline | Existing 12s application read context, inside SDK transport/retry budgets |
| Upstream responses | Existing SDK 8 MiB default body bound and strict domain validation |
| Ingress | One process-wide 10 requests/s bucket with burst 20; excess returns 429 and Retry-After |
| Active callers | At most 32 API requests; excess returns 503 without an application queue |
| SDK admission | Existing shared weighted controller, bounded FIFO queue, attempt permits, cooldown and read retries; unchanged |
| Shutdown | SIGINT/SIGTERM stops readiness and intake, drains up to 15s, then closes; client pools are cleaned up on return |

This is a local/single-process review baseline, not a public-production service certification. Before public upstream deployment, define a source freshness policy, add bounded metadata caching/request coalescing, deliberate account-cache privacy/cardinality rules if any, appropriate caller/edge abuse protection, metrics and sanitized request correlation, and coordinate budgets for shared egress/multiple processes. The global ingress bucket can be exhausted by one caller. A browser's query cache and a process-local SDK limiter do not provide distributed protection. No Redis, database, broker or extra custody infrastructure was introduced.

## Track C extension boundary

Keep the existing read-only SDK as the canonical admitted HTTP observation layer. The minimal existing read contracts are metadata discovery, one encoded-side book, native-account balances and historical settlement reports. Any future Elysium adapter must establish its own official per-network address, ABI, namespace, units, activation, freshness and trust semantics before selection. This baseline defines no EL1Read/EL1Write selectors or placeholders.

The governing rule remains **Elysium first; Hyperliquid wherever Elysium support is unavailable or cannot be verified**, independently per operation. Current observations use the inherited Hyperliquid SDK. New native signing/order/cancel/status/reconciliation code belongs outside automatic read retries, with explicit capability policy and immutable provider/network/account/asset identity before authorization. Never migrate an ambiguous pending financial operation between providers. Native settlement and HTTP reporting must remain separate; no collateral, synthetic assets, payout contracts or agent registration is justified by this read-only baseline.

Track C work already exists on `track-c/protocol-verification`; it is not rolled back or silently merged here. Later coordinated integration must reconcile shared API lifecycle/provenance, frontend read helpers and CI changes against this baseline, retain the newly completed SDK documentation and tests, and independently verify any new exported interfaces. No Track C financial component is a dependency of this PR.

Repository license selection and release publication remain maintainer decisions. Existing third-party notices remain unchanged. Historical captures lack retrieval timestamps; that absence is retained. The integration PR must be reviewed before any main merge or deployment.
