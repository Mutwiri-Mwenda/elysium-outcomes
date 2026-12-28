# Kataret design system

## Reference study

Both codex.io/launchpads and omnibus.cash were rendered in Chrome at 1440 and 390 pixels and captured for internal review. Codex uses a charcoal canvas, bright lime calls to action, fine rectangular dividers, compact financial rows and a narrower stacked mobile hierarchy. Its launchpad tabs change the adjacent data view. Omnibus uses a left-aligned consumer headline, rounded action links, a prominent sculptural visual, spacious sections and accordion disclosures. Its mobile layout stacks the hero and illustration. Some long-scroll animated sections stayed visually sparse under reduced motion.

The Kataret identity uses the Kataret wordmark, an italic k mark and concentric CSS forms. The tagline remains “The future is a market.” These assets were created for this application. The reference screenshots are internal evidence and remain outside the tracked source.

## Tokens and type

The canonical tokens live in frontend/src/app/globals.css. Background #101110, secondary #1B1D19, text #F5F5F0, muted #A4AA9E and accent #D5F6A0 form the base palette. Bid and ask colors use restrained sage and peach. Borders define surfaces with small four-to-six-pixel corners. The spacing unit is eight pixels, with half-unit adjustments for compact financial rows.

Instrument Sans is self-hosted for navigation, body and headings. Instrument Serif italic supplies the editorial hero emphasis. Financial values use monospaced, tabular figures. Editorial headings scale from mobile to desktop. Responsive breakpoints at 600, 800 and 1100 pixels reflow the hero, discovery rows and detail columns. The account table scrolls deliberately on narrow screens.

## Routes and components

| Route | Purpose |
|---|---|
| / | Editorial introduction, historical market preview, categories, protocol explanation, FAQ |
| /markets | Search, category and grouped-reference filters, 20-row pagination, list/card views |
| /markets/[id] | Side-specific books, exact analytics, original definition, question associations, settlement lookup |
| /portfolio | Public address lookup, ordinary spot/outcome views, total and held values |

The shared shell provides navigation, source status, session-persistent network selection, footer, mobile navigation and skip link. Customized shadcn-style button variants use class-variance-authority, clsx and tailwind-merge. Radix Dialog and Tooltip primitives provide keyboard and focus behavior. The common UI also includes inputs, skeletons, empty/error states, provenance labels and paginated tables. TanStack Table is deferred because native tables and bounded pagination cover current interactions. TanStack Query deduplicates equal query keys with a 60-second stale interval, one browser retry and no polling. Motion is limited to the hero and respects the global reduced-motion rule.

The root layout is a server component. Interactive route panels are client components with Zod-validated API envelopes. Fonts are bundled locally. Page bundles are split by Next.js routes.
