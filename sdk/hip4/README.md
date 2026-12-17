# HIP-4 SDK

Install the development branch with `go get github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4@track-a/hip4-market-data` using Go 1.26.12.

From the repository root, run `go run ./examples/hip4-discovery` and `go run ./examples/hip4-market-data`. Both commands use historical fixtures on localhost and the exported SDK API.

Construct a Client with an explicit Network. Propagate contexts. Default clients share process-local admission. Configure RetryPolicy, RetryBudget and RateLimiter through Config. Keep a client for concurrent reads and close idle connections when finished. Callers own returned slices and synchronize mutations.

See the [interface inventory](../../docs/sdk/hip4-interface.md), [release proposal](../../docs/sdk/hip4-developer-release.md) and [protocol evidence](../../docs/research/hip4-market-data.md).
