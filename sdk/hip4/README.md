# HIP-4 SDK

Install the development branch with `go get github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4@track-a/hip4-market-data` using Go 1.26.12.

From the repository root, run `go run ./examples/hip4-discovery` and `go run ./examples/hip4-market-data`. Both commands use historical fixtures on localhost and the exported SDK API.

Construct a Client with an explicit Network. Propagate contexts. Default clients share process-local admission. Configure RetryPolicy, RetryBudget and RateLimiter through Config. Keep a client for concurrent reads and close idle connections when finished. Callers own returned slices and synchronize mutations.

`Client.OutcomeCandles` reads native outcome candles with exact decimal prices and volume. Availability depends on the outcome, network and requested window. Each physical attempt reserves 105 request-weight units for the documented maximum response; the default burst fails closed. Applications that enable candles must explicitly configure sufficient shared admission capacity within the provider budget. See the [historical data evidence](../../docs/research/hip4-historical-data.md).

See the [interface inventory](../../docs/sdk/hip4-interface.md), [release proposal](../../docs/sdk/hip4-developer-release.md) and [protocol evidence](../../docs/research/hip4-market-data.md).
