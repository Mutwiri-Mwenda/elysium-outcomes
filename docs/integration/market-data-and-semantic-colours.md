# Native data authority and visual semantics

Native HIP-4 market metadata, prices, displayed liquidity, history and reported settlement continue to use the existing SDK, shared streams, history and deterministic scanner. Verified Elysium functionality remains preferred wherever available; unverified equivalent support retains the existing Hyperliquid fallback. No financial arithmetic, source weighting, source observations, approval plans, execution transports or signal thresholds change in this refinement. AI is optional evidence interpretation, never a source of financial facts.

## CoinGecko evaluation

CoinGecko is suitable as an optional **context-only** source: [coin metadata/images by canonical ID](https://docs.coingecko.com/reference/coins-id) and [underlying reference prices with last-updated timestamps](https://docs.coingecko.com/reference/simple-price). Its [rate-limit/error documentation](https://docs.coingecko.com/docs/errors-and-rate-limits) distinguishes authenticated plans and shared-IP keyless limits; errors also consume budget.

No CoinGecko integration or new requests are enabled here. Adoption should use an explicit verified asset-ID map (never ambiguous ticker matching), server-side credentials and bounded caching, attribution, logo licensing review, timestamps and a labelled “underlying reference price” section. CoinGecko logos/metadata must not replace native market identity/rules; a crypto USD reference price must never enter outcome probability, book depth, signal evaluation, settlement, order calculations or execution decisions. Failures must leave native markets working. There is no paid-provider dependency or automatic AI spending.

## Independent tokens

Brand accent stays `#D5F6A0`. Yes identity `#22C55E` / tint `#142E20`; No identity `#EF4444` / tint `#351C20`. Movement positive/negative/unchanged/unavailable, book bid/ask, selection and neutral outcomes have separate logical tokens, even where values overlap. Red normal text on the requested No tint has only 4.17:1 contrast; the accessible red text variant `#FF7070` is used on that tint, retaining exact requested red for borders/bars/selected fills. Selected red/green fills use dark text, not low-contrast white.

Identity is recognized only from actual literal Yes/No metadata labels or the existing documented template aliases. Side position never supplies identity. Other labels stay intact and neutral in selectors, with stable accessible categorical colours for charts. Portfolio resolves labels through the existing shared network-qualified catalogue; unknown labels remain neutral. Balances and entry notional are not fabricated P&L.

Signed movement styling uses the existing exact decimal comparator: positive green, negative red, zero neutral and missing explicitly “Unavailable”. A rising No is green movement; a falling Yes is red movement. Identity and movement may therefore differ on the same card. Book bids remain green and asks red under either selected outcome.

Historical series retain stable identity colours across ticks/timeframes. Independent comparison series use a stable categorical palette and visible labels; current quote overlays use the same outcome colour with a dashed style. Existing native charts render candle closes as a line, not candlestick glyphs: no chart conversion or synthetic candles were introduced. Future candlestick rendering must colour each actual bar by its own open/close direction, independently of outcome identity. No whole historical series is coloured by its latest change; no complementary prices or grouped normalization are invented.

Updated component, regression/browser, contrast and screenshot evidence is recorded with PR #8. No merge, deployment, financial execution, signatures or approval-plan changes are performed.
