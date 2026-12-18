# Kataret typography and readability

## Measured references

Inspected the live [Polymarket](https://polymarket.com) discovery interface and [Hyperliquid](https://app.hyperliquid.xyz) terminal in Chrome on 18 December 2026. `frontend/typography-audit.mjs` reads actual computed CSS (family, size, weight, line height, letter spacing, numerical variants and OpenType features) and uses Chrome DevTools Protocol `CSS.getPlatformFontsForNode` on visible text. Raw measurements and viewport captures are in `experiments/typography/*-computed.json` and the adjacent reference images. These are samples, not claims that every page uses one uniform style.

| Observed reference | Computed measurements |
| --- | --- |
| Polymarket font | `interCore, interExtended, "interCore Fallback"`; DevTools reports rendered Inter Variable |
| Discovery titles/buttons | Samples at 14px / 600 / 16–20px line height, about −0.09px tracking |
| General text/metadata | 14px / 400 / 20px; 13px / 500 / 19.5px |
| Probability numerals | 20px / 600 / 24px, −0.2px tracking, `tabular-nums` |
| Hyperliquid font | `OurFont, system-ui, "Segoe UI", Roboto, Ubuntu, "Helvetica Neue", sans-serif`; visible text renders Inter according to DevTools |
| Terminal navigation | 12px / 400 / 15px, normal letter spacing |
| Dense financial rows | 12px / 400 / 23px; `lining-nums tabular-nums`, normal letter spacing |

Kataret adopts the references' stronger text hierarchy, readable sans serif and numerical alignment, while using the user's larger target sizes instead of copying their smallest labels. A direct comparison of the captured Instrument Sans baseline and Inter application confirms clearer separation between headings, values, controls and metadata. Inter is locally served through Fontsource (400/500/600); no runtime Google Fonts requests. Instrument Serif remains on landing/editorial elements.

## Application scale and layout

Body 16px; page headings 32px desktop / 28px mobile; section headings 23px; market titles 18px / 17px mobile; probabilities 28px; navigation 15px; outcome buttons 15px; signal headlines 20px; signal descriptions 15px; inputs 16px; financial tables 14px; dense book values 13px; secondary labels at least 13px. No weight below 400 is introduced. Tight uppercase labels and wide tracking are reduced.

Cards and panels receive 20–24px padding, primary controls at least 44px high (inputs 48px; compact chart controls 40px), wider trading columns, increased table row spacing and earlier responsive stacking. Complete outcome labels and prices receive their own rows rather than ellipsis or smaller fonts. Financial values retain exact strings and tabular digits; monospace is reserved for dense book columns and literal technical data. Horizontally scrollable financial tables retain their dimensions and now support keyboard focus with named regions.

Charcoal backgrounds, lime brand accent, green Yes, red No, independent movement/book colours, provider architecture, observations, calculations and execution logic are unchanged. No wallet/signing, financial actions or approval-plan changes occur.

## Review and verification

[Before screenshots](../../experiments/typography/before/) and [after screenshots](../../experiments/typography/after/) cover landing, Markets, market table, terminal, Signals, Liquidity, Portfolio, testnet and protocol status at 1440px and 390px. Extra detail captures show complete market buttons, book columns and the research interface. Computed Kataret measurements are recorded alongside the images. [Populated controlled acceptance captures](../../experiments/typography/populated/) also show signal cards, terminal charts and liquidity at desktop/mobile widths, using the existing opt-in test harness rather than fabricated product observations.

`npm run verify:typography` checks all 18 views for loaded Inter, minimum readable label sizes, page overflow and WCAG A/AA violations. Existing regression, semantic-colour and accessibility suites remain intact; an initially discovered mobile quote-table keyboard issue was fixed in markup rather than suppressing its check. The inherited Go→Next SSE, terminal and GHI browser harnesses also pass, including populated signal/liquidity views, native historical charts and exact order previews at six widths. Exact financial and signing tests are unchanged. The CI workflow runs the new typography check with inherited regressions.

Local startup from the G–I worktree remains `API_PORT=8093 WEB_PORT=3104 ./scripts/start-local.sh upstream`; use `fixture` for comparable historical captures.
