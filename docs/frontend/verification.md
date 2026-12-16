# Track B verification

Production compilation passed with Next.js 16.5.2 using webpack. The initial Turbopack production compile stalled and was stopped. The build script now selects webpack. TypeScript strict checking passed. The package install audit reported zero vulnerabilities.

Playwright rendered landing, discovery, detail and populated portfolio at 375, 390, 768, 1024, 1440 and 1920 pixels. The 24-view pass reported no uncaught page errors and no page-level horizontal overflow. Screenshot sets include loading, empty and error states. The detail screen includes the order-book tables. Both reference sites were independently captured at desktop and mobile widths.

Axe checked WCAG 2 A/AA and 2.1 AA on the four primary desktop screens and reported zero violations. Dialog dismissal with Escape, mobile navigation and reduced-motion rendering were exercised. Automated results cover the inspected screens and do not replace assistive-technology usability testing.

A local production navigation sample across six widths measured median navigation durations of 82.6 ms for landing, 23.2 ms for discovery, 23.1 ms for detail and 14.9 ms for portfolio. These warm-loopback values measure browser document navigation, independently of asynchronous SDK retrieval. They establish no remote-network or Core Web Vitals target. Raw navigation timing is included with browser-results.json in the external review bundle.

The Go exact-boundary test verifies full uint64 timestamps and order counts and a quantity beyond JavaScript's safe-integer range remain strings. Go API tests, race tests, repository build and API vet passed. No public upstream load tests were used.

## Reproduction

Start the Go API and production frontend as described in integration.md. Install Chrome or adjust the Playwright channel for your environment. From frontend run the verification commands with an optional ARTIFACT_DIR.

    npm run typecheck
    npm run build
    npm run verify:browser
    npm run verify:accessibility
    npm run verify:interactions

## Remaining work

The fixture dataset has two captured books for outcome 62958 and a limited set of account and settlement captures. Most historical metadata definitions therefore have no captured book. Explicit unavailable states represent that limit. Live mode requires operational caching, egress coordination, access controls and freshness policy before public deployment. Price history and financial execution depend on verified future capabilities. Grouped question references retain their original names and IDs. Template text can contain unresolved labels.
