# Elysium Interoperability Research

Date: 2026-12-10

## Verified

- Elysium testnet chain ID: 99801.
- Public JSON-RPC connectivity.
- Historical block retrieval.
- Immediate parent-block continuity.
- Support for latest, safe and finalized block tags.
- Observed block interval: approximately 400 ms.
- Observed latest-to-finalized timestamp gap: 614 seconds.

## Compatibility experiment

An identical oracle-price request was submitted to
system address 0x0000000000000000000000000000000000000807
on HyperEVM testnet and Elysium testnet.

HyperEVM returned an encoded oracle price.
Elysium returned empty data (0x).

The tested conventional HyperEVM oracle interface
did not demonstrate compatibility on Elysium.

## Unverified dependencies

- EL1Read deployment and ABI.
- EL1Write deployment and ABI.
- HIP-4 order execution.
- HIP-4 outcome asset interoperability.
- Authenticated settlement retrieval.
- Builder revenue attribution and distribution.

## Engineering decision

Do not implement speculative integration interfaces.
Do not deploy financial settlement contracts until
the required protocol dependencies are verified.

Continue independent HIP-4 SDK development.

## Evidence

Raw experimental responses are retained in
experiments/elysium/.

## Track C supplement — 16 December 2026

The original oracle probe describes only that conventional HyperEVM request. It cannot determine the presence of an Elysium-specific interface. Current documented Elysium chain IDs were verified via public RPC. The linked EL1Read quickstart redirects to an overview, and the writer documentation still describes a future upgrade without a callable HIP-4 ABI/address pair. See [deployment evidence](track-c/evidence.md) and experiments/track-c. The older observations remain historical rather than current finality or performance guarantees.
