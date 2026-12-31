# Configuration

| Scope | Setting | Behavior |
|---|---|---|
| Railway | PORT | Platform decimal 1–65535, image defaults to 8080. Invalid values fail startup. |
| Container | GOMEMLIMIT, GOMAXPROCS | 384MiB soft target and two logical processors. Set external hard limits too. |
| Backend | KATARET_SCANNER_THRESHOLDS | Leave unset for validated defaults. |
| Vercel | OUTCOMES_API_URL | HTTPS origin https://api.kataret.xyz at build time. Rebuild after changes. No path, key or query. |
| Local | API_PORT, WEB_PORT | Only for scripts/start-local.sh. Unset PORT for local fixture or upstream sessions. |

The production build tag forces public mode even without PORT. Public startup rejects arguments and skips plan, journal and AI provider initialization. No approval, signer, exchange key, AI billing key or NEXT_PUBLIC secret belongs in either service. The Elysium probe retains its official endpoints. For future vendors select a reviewed endpoint per network server-side, resolve a credential reference from the host secret store, redact URL paths and verify chain identity before accepting any response. No arbitrary URL override or paid connector is active.
