# Unreleased acceptance corrections

The approved minimum is Go 1.26.12. Existing deterministic tests now use stable testing/synctest. Decimal inputs and outputs permit 8,192 coefficient digits, counting zeros. Division accepts at most 128 fractional digits. These SDK resource limits apply independently of protocol limits. Signed crossed-book spreads are preserved. Live recent trades remain restricted by response-dependent admission costs.
