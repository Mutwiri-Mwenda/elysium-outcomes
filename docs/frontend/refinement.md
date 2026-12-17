# Landing refinement

The refinement retains the current app routes, SDK contract and charcoal/celadon identity. The content container is capped at 1,440 CSS pixels with 32-pixel desktop gutters, yielding 1,376 pixels of content at 1440 and 1920 viewports. Header type, logo, navigation rhythm and source selector contrast are increased. The hero keeps its original mixed-type headline and uses a larger original CSS illustration. Secondary copy is more readable and inter-section spacing is reduced.

The market preview now comes from the existing Go metadata API. The new featured section immediately follows the hero and shares its TanStack Query cache with discovery. It requests metadata only, shows five definitions, and filters by the existing navigation categories. No book requests or financial values are manufactured for these rows.

The Yes/No display aliases apply only to exact template:Yes and template:No strings on template-named markets. Camel-case template identifiers are spaced for readability without inventing a market question. Original side values and model data remain intact. Link titles identify the protocol values, and an expandable original-values section exposes names and side strings. Unknown labels retain their original form. Hyperliquid documents that standalone side strings consist of template: plus the template side name. [Official deployer documentation](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/hip-4-deployer-actions)

All frontend source, package manifests, lockfile, styles and browser scripts are copied to the shared repository frontend directory. The minimal existing API and frontend documentation are present in cmd/outcomes-api and docs/frontend. SDK source is inherited from Track A and receives no refinement edits. The isolated Track B checkout remains the Git checkpoint location because shared main contains existing uncommitted copies from other work.

Before/after landing captures at 1440, 1920 and 390 pixels and verification output are stored in review-artifacts/track-b-refinement. Run the existing scripts from frontend with ARTIFACT_DIR set to that directory.

Verification covers the existing 24 responsive route renders, interactive search/card/book/network/settlement/account flows, axe WCAG checks, and production compilation. Both the isolated branch and the complete shared frontend folder compile successfully. API observations retain fixture labeling, original labels and exact values. Shared source includes a README explaining the pending Track A backend integration dependency.
