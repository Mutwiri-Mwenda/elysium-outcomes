# Elysium precompile verification — Track J

> Historical report. See the [December 28 activation matrix](../research/track-j-2026-12-28.md) for current HIP-4 evidence and remaining gates.

Reviewed 19 December 2026 UTC. Evidence is in `experiments/track-j/` (raw documents, redirect headers, normalized text, request descriptions, timestamps and SHA-256 hashes). A successful HTTP status is not interface evidence. This updates, rather than replaces, the Track C historical evidence.

## Authoritative findings

- [Overview](https://elysium.kinetiq.xyz/docs/what-is-elysium) reports stock ArbOS 61 and a post-launch read/write upgrade. An approximate deployment schedule is not activation evidence.
- [EL1Read quickstart](https://testnet.elysium.kinetiq.xyz/docs/el1read) returned HTTP 200 **after redirecting to the overview**. It did not yield a reader interface.
- [Market data](https://testnet.elysium.kinetiq.xyz/docs/hypercore-market-data) describes books, prices, balances, positions and aggregates, source block/time, commitments and stale-data behavior. General functionality is **Reported**; deployment and HIP-4 behavior remain **Unverified**. Publisher latency figures were not benchmarked.
- [Writer](https://testnet.elysium.kinetiq.xyz/docs/trading-on-hypercore-from-elysium) describes an upgrade-dependent keeper, trade-only agent, native user account, revocation, optional gas escrow and nonce-deduplicated callbacks. These are **Reported**, not demonstrated here.
- [Contract inventory](https://testnet.elysium.kinetiq.xyz/docs/contract-addresses) explicitly describes mainnet even on the testnet hostname. It lists bridge/system/token contracts, but provides no usable HIP-4 reader/writer address plus ABI. Ordinary bridge addresses cannot substitute.
- [Connection documentation](https://testnet.elysium.kinetiq.xyz/docs/connecting-to-elysium) identifies network endpoints. Testnet 99801 and mainnet 99901 were independently observed.

These findings are consistent with saved Track C's missing callable interface and sequencer-attestation limitations. Search discovery did not establish an official Elysium HIP-4 implementation repository or newer activation announcement. Third-party modeled interfaces were not adopted as official protocol ABIs. No exhaustive claim about unpublished or private interfaces is made.

## Live observations

| Network | Chain ID | Pinned block | Block hash | Observed UTC | ArbSys return / Nitro ArbOS |
|---|---:|---|---|---|---|
| Testnet | 99801 | `0x2351829` | `0xf58412eb660ab83247ab636914603154ec2e72730c8e746db55c37e3fa17bc87` | 2026-12-19 06:58:22 | 116 / 61 |
| Mainnet | 99901 | `0x1a5b15e` | `0xf500f7cf8a581deefe2e47ac97c9bd11407de3810eaf26e75f8bdd7178150b82` | 2026-12-19 06:58:25 | 116 / 61 |

`cmd/elysium-probe -network <network> -system` used the new bounded client for chain ID, block number and number-pinned block lookup. `eth_call` and `eth_getCode` used official ArbSys address `0x0000000000000000000000000000000000000064` at that block. The version signature `arbOSVersion()` derives selector `0x051038f2`. The [official interface](https://github.com/OffchainLabs/nitro-precompile-interfaces/blob/main/ArbSys.sol) specifies a 55 offset: the observed uint256 116 means Nitro ArbOS 61. The archived revision API response records source history; latest path revision was `fe4121240ca1ee2cbf07d67d0e6c38015d94e704`. ArbSys code returned `0xfe` on both networks. Code size is not an availability test for a native precompile.

These observations verify the five allowed RPC methods and the standard ArbSys version interface, **not** EL1Read/EL1Write or HIP-4. No speculative address/selector probing occurred. The initial independent latest-block capture has its own block numbers; mainnet advanced between calls. It is not a combined atomic snapshot.

## Evidence interpretation

**Verified** means the stated narrow operation has appropriate live evidence plus an official interface. **Reported** means official prose without independent demonstration. **Unverified** means evidence is insufficient for the specific operation/network. A reported generic read does not verify an outcome read.

No official HIP-4 units, asset encoding, ABI, activation block, per-call limits, gas budget or callback authentication interface was established for Elysium. No HIP-4 native eth_call was attempted. An empty eth_call is rejected by the client; empty code alone is permitted and proves neither presence nor absence of functionality. Source documents retain contradictions between present-tense marketing and upgrade-dependent availability rather than resolving them by assumption.
