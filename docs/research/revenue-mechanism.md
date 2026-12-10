# Revenue Mechanism Research

Date: 2026-12-10

## Elysium sequencer revenue

Arbitrum documents a commitment to allocate 25%
of Elysium sequencer revenue to eligible builders.

This is a collective allocation, not a guaranteed
individual application revenue share.

Unverified:
- Eligibility and registration.
- Application-level revenue attribution.
- Gross versus net revenue calculation.
- Distribution contracts and payment frequency.

## Hyperliquid builder fees

Hyperliquid supports protocol-level builder fees
with explicit user authorization.

Recent HIP-4 documentation describes builder fees
on both buy and sell outcome orders.

Older documentation describes sell-side fees only.

Unverified:
- Currently deployed HIP-4 fee behavior.
- Elysium integration support for builder attribution.
- End-to-end fee collection and distribution.

## Engineering decision

Do not introduce custom application fees at this stage.

Prefer native protocol revenue mechanisms where
technically supported and explicitly authorized.

Do not assume revenue eligibility or implement
undocumented distribution contracts.

## Sources

https://blog.arbitrum.io/elysium-joins-the-programmable-economy/

https://hyperliquid.gitbook.io/hyperliquid-docs/trading/builder-codes

## Status

Revenue mechanisms documented.
End-to-end revenue collection remains unverified.
