# Milestone 1 acceptance audit

Integration follow-up, 16 December 2026: the Track A/B integration branch closes the public Go documentation condition below. Exported declarations, methods, constants, errors and fields now have comments, checked by `go run ./tools/check-sdk-docs`. Token comparison against Track B's inherited SDK confirms documentation-only changes to production SDK code. The original dated assessment remains below as history. Repository licensing is still a maintainer decision; no license or release tag was selected.

Baseline d5adc154a2cf00bd31e5a590d204ae512a757e45. Scope is the existing public Go SDK. The audit resumed from the recovered branch. User approval specifies Go 1.26.12 and stable testing/synctest. All production and test builds now use the default GOEXPERIMENT. The migration preserves the deterministic test cases and changes their bubble entry points from Run to Test.

## Findings and resolutions

| Severity | Finding | Resolution |
|---|---|---|
| High | Arbitrarily long decimal coefficients and caller-directed scale caused avoidable allocation and CPU work | Validate at most 8,192 coefficient digits before rational parsing. Bound escaped decimal JSON input, requested division scale to 128, and returned values to the same coefficient limit. |
| High | Original Go 1.24.4 scanner reported standard-library advisories | Approved Go 1.26.12 migration. The current govulncheck scan reports no vulnerabilities. The original log was lost with the former temporary workspace and is historical conversational evidence only. |
| Medium | Crossed book observations lost signed spreads | Preserve the mathematical ask-minus-bid result and midpoint. Existing empty-side and zero-denominator errors remain. |
| Low | Malformed custom URL could leak input through parsing errors | Return a fixed invalid-base-URL diagnostic. |
| Operational | HTTP and custom endpoint provenance depend on trusted configuration | Credentials, paths, fragments and redirects are rejected. Remote users should configure trusted HTTPS endpoints and proxies. Standard TLS verification remains enabled. |
| Operational | Shared egress can exceed process-local scope | Existing weighted admission, bounded queues, deadlines, retries and cooldown remain. Multi-process coordination is a consumer responsibility. |
| Product | Settlement HTTP reports, native ownership and complementary book views have limits | Existing evidence and feasibility documents preserve authentication, Elysium interoperability and shared-liquidity limitations. |

The coefficient limit preserves the existing 4,103-character compatibility test while bounding untrusted and caller-constructed values. Exact operations use private math/big.Rat intermediates. Up to two bounded operands participate per primitive. Products and aligned decimal intermediates are bounded by roughly twice the supported coefficient length plus carry, and division adds at most 128 decimal positions. Result validation returns an error beyond the supported range. No financial float is introduced. Decimal values remain immutable text with preserved wire spelling. Comparison supplies numerical equality and sign. Quantization uses division by one with explicit rounding.

The original scale-100,000 benchmark reported 12.30 ms and 2.23 MB for 1/3. That temporary log was lost. The new benchmarks measure current operations and input characteristics in acceptance_test.go. The cap is an SDK resource choice, independently of protocol numeric limits. Exact terminating results use RoundExact. Directed and half-even modes cover both signs and ties. Other modes, aggregate trade windows and execution estimates remain deferred pending consumers and verified execution semantics.

## Acceptance traceability

S means satisfied with named implementation evidence. D means intentionally deferred. P means partially satisfied and identifies the outstanding condition. N means outside the supported surface. Verification logs and coverage are stored in the external review bundle. These rows cover every numbered acceptance subsection and the final demonstration.

| Original requirement | Status | Source and test evidence |
|---|---|---|
| Baseline and scope §§1–4 | S | Recovered d5adc15, git history and remote refs. Existing read.go, prepared_request.go and admitted_attempt.go reused. |
| 1.12.1 Financial evidence | S | docs/research/hip4-domain-schema.md, hip4-market-data.md and historical experiments/hip4 captures retain quoted prices, sizes, balances, hold, notional, fees and fractions. Universal execution precision and rounding remain unverified. |
| 1.12.2 Representation | S | domain_values.go and decimal_arithmetic.go. Immutable wire text with private rational intermediates. Arbitrary-precision coefficient/scale and scaled-integer alternatives require additional alignment or a universal-scale policy. |
| 1.12.3 Construction | S | Decimal.Validate, ParseDecimal, Decimal.UnmarshalJSON, TestDomainExactIdentifiersAndDecimals, TestAcceptanceResourceBounds. Empty, exponent, Unicode and invalid forms are rejected by ASCII digit grammar. Optional missing/null states remain separate. |
| 1.12.4 Exact primitives | S | Decimal Add, Sub, Mul, Cmp and Quo, decimal_arithmetic_test.go. Sign/equality use comparison. Quo by one supplies scale conversion and quantization. |
| 1.12.5 Rounding | S/D | TestDecimalDivision and FuzzAcceptanceOracle verify exact, toward-zero, floor, ceiling and half-even. Additional modes deferred because current consumers require no additional policy. |
| 1.12.6 Books | S/D | market_arithmetic.go and market_arithmetic_test.go. Signed spreads, midpoint denominator, exact side depth and explicit empty states. Execution estimates deferred because no execution consumer is supported. |
| 1.12.7 Trades | S/D | OutcomeTrade.Notional and TestFixtureMarketData. Offline per-record calculation preserves rows and repeated hashes. Aggregates and VWAP deferred pending window and denomination requirements. |
| 1.12.8 Balances | S | TotalLessHold, TestSpotBalances and TestMarketArithmetic. Signed field difference has no authoritative spendability claim. |
| 1.12.9 Settlement | S | SettlementFraction.Validate and Complement, domain_settlement_test.go, settlement_report_test.go and oracle. No redeemable collateral calculation. |
| 1.12.10 Financial errors | S | ModelError, ErrDecimalScale, ErrRoundingMode, ErrInexactDivision, ErrDivisionByZero and ErrEmptyBookSide. Incompatible cross-asset aggregation N. |
| 1.12.11 Tables and oracle | S | decimal_arithmetic_test.go, TestAcceptanceResourceBounds, FuzzAcceptanceOracle. Expected product and quotient use int64 arithmetic over bounded cents, independent of production math/big.Rat. |
| 1.12.12 Properties | S | FuzzDecimalSumRoundTrip and FuzzAcceptanceOracle cover inverse addition, multiplication and comparison against an independent oracle, settlement complements and operand stability. FuzzAcceptanceLaws verifies associativity, commutativity, identities, distributivity and comparison transitivity. |
| 1.12.13 Fuzz | S | FuzzAcceptanceOracle, FuzzDomainDecimal, FuzzOrderBook and existing decoder targets. New oracle runs at least 60 seconds with actual counts in bundle. |
| 1.12.14 Performance | S | BenchmarkAcceptance covers parsing, add/subtract/multiply/compare, division, quantization, spread, depth and complement with allocations. Inputs are 0.50545 and 99999.125. |
| 1.13.1 Inventory | S | External inventory lists unit, domain, transport, resilience, integration, fuzz and benchmark functions by file. |
| 1.13.2 Fixtures | S/P | experiments/hip4 original JSON files and examples' request maps. Mainnet/testnet metadata and settlements are named by network. Book/trade IDs and public account addresses identify captures. Exact retrieval timestamps and HTTP statuses were not retained in individual JSON bodies. |
| 1.13.3 Requests | S | market_metadata_test.go, marketReadClient in order_book_test.go, prepared_request_test.go and internal/transport tests. Method, path, type, body, headers, validated identifiers and weighted attempts. |
| 1.13.4 Responses | S | domain_compatibility_test.go, market_metadata_test.go, order_book_test.go, account_balances_test.go and settlement_report_test.go. Exact text, zero/null/missing, wrong types, unknown fields, malformed values and identity rejection. |
| 1.13.5 Discovery | S | examples/hip4-discovery main and fixture test exercise both networks, encoding, descriptions, grouped and unresolved references. |
| 1.13.6 Market data | S/D | examples/hip4-market-data and TestFixtureMarketData. Both books, midpoint/spread/depth, ordinary and outcome balances, report and absent report, complement, offline trade. Live recentTrades remains restricted. |
| 1.13.7 Network context | S | TestOutcomeMetaHistoricalFixtures and TestOutcomeSettlement preserve configured provenance. OutcomeKey includes Network. Client configuration remains responsible for matching custom origin to network. No cache exists. |
| 1.13.8 Precision | S/N | TestDomainExactIdentifiersAndDecimals, TestOrderBookValidation, TestOutcomeTradeWireValues and public example output preserve full text and uint64. App DTO changes N. |
| 1.13.9 Resilience | S | TestMarketReadsChargeRetries, admitted_attempt_test.go, admission_budget_test.go, failure_injection_test.go and congestion_regression_test.go. Pipeline independently charges attempts and preserves context/error identities. |
| 1.13.10 Concurrency | S | TestSDKStressLocalHTTP, virtual admission stress and overload tests, transport cleanup tests, race suite and 20 targeted repetitions. |
| 1.13.11 Evolution | S | TestDomainReuseAndUnknownFields, TestDomainOpaqueVariants, description tests and TestOutcomeTradeWireValues. |
| 1.13.12 Failures | S | failure_injection_test.go, book/settlement identity tests, invalid fractions and admission exhaustion. No shared mutable financial state. |
| 1.13.13 Live smoke | D | Optional live probes add upstream volatility. Deterministic fixtures and local failure injection provide CI contracts. |
| 1.13.14 Consumers | S | Both examples use the exported module API. Example fixture tests verify application-facing output, network context and absent values. |
| 1.14.1 Public audit | S | docs/sdk/hip4-interface.md and exported API inventory. ErrCrossedBook export retained for compatibility. |
| 1.14.2 Go docs | P | Existing exported model/method comments plus doc.go. Some older exported constants and configuration fields rely on grouped or external documentation. |
| 1.14.3 README | S | sdk/hip4/README.md links install, quick start, configuration, lifecycle, errors, capability and testing references. |
| 1.14.4 Examples | S | Both fixture commands compile and execute, with main_test.go assertions. |
| 1.14.5 Architecture | S | Root README request lifecycle and linearization points, docs/adr/0001-protocol-architecture.md and this arithmetic decision. |
| 1.14.6 Evidence | S | Three research documents above and release proposal retain verified/observed/unverified distinctions. |
| 1.14.7 Security | S | Findings table, transport/domain review, current govulncheck report. Scanner checks known vulnerabilities for selected build configuration. |
| 1.14.8 Dependencies | S/P | go.mod/go.sum and go mod verify. x/time v0.11.0 retains BSD-3-Clause LICENSE. No new runtime dependency or module split. Repository license remains absent and needs maintainer determination before broad redistribution. |
| 1.14.9 Go | S | Explicit approval for 1.26.12 and stable synctest. Build and tests run without experimental flags. |
| 1.14.10 CI | S locally | .github/workflows/hip4-go.yml includes setup, module integrity, formatting, build, tests, race, vet, coverage and fixture examples. Remote run result recorded separately. |
| 1.14.11 Versioning | S | CHANGELOG.md, developer release proposal and installation instructions. v0.1.0 remains a proposal. |
| 1.14.12 Checklist | P | Local verification and security evidence complete. Partial documentation and redistribution conditions above prevent unconditional release acceptance. |
| 1.14.13 Limitations | S | Release proposal and feasibility summary preserve trade admission, process-local limits, historical snapshots, protocol unknowns and Elysium gates. |
| Demonstration §5 | S | Both public examples jointly cover discovery, IDs, descriptions, historical references, reads, arithmetic, balances, settlement, missing data and network identity. |
| Invariants and scope §§6–8 | S | Existing admission and transport pipeline preserved. No transactions or other-track changes. |
| Verification/Git/report §§9–13 | P | Actual local logs and bundle supplied. Final Git, PR and CI disposition recorded in engineering report. |

## Remaining technical debt

Medium acceptance debt includes the remaining grouped exported Go documentation. Historical capture fetch times/statuses are unavailable and must stay unknown. Repository redistribution license requires a maintainer decision. Optional execution analytics, live recent trades, distributed admission and future protocol variants remain intentionally deferred.

Developer integration is appropriate for the supported reads and pure arithmetic after CI passes. Unconditional Milestone 1 acceptance and release publication require resolving the partial criteria. Product feasibility and production financial readiness continue to depend on verified Elysium interoperability and authenticated settlement.
