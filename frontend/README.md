# Elysium Outcomes frontend

This directory contains the complete Next.js frontend, styles, runtime API schemas, package manifest, lockfile and Playwright verification scripts.

From this directory run npm ci, npm run build, then npm start. The application listens on http://127.0.0.1:3000. Use npm run dev during development.

The frontend proxies /api requests to the Go application API at http://127.0.0.1:8080. Set OUTCOMES_API_URL before building to select a different application API origin. The API requires the Track A SDK checkpoint inherited by track-b/frontend. Run go run ./cmd/outcomes-api from that branch's repository root. The shared main checkout still awaits coordinated backend integration, so its older SDK source cannot yet build the new API.

Fixture mode is the API default and is labeled throughout the interface. Go performs all financial calculations. Browser DTOs retain exact decimal and identifier strings. See ../docs/frontend/integration.md for endpoints and capability limits.

Run npm run typecheck, npm run verify:browser, npm run verify:interactions and npm run verify:accessibility with the frontend and API running. Set ARTIFACT_DIR for verification screenshots and reports. Browser scripts use the installed Chrome channel.
