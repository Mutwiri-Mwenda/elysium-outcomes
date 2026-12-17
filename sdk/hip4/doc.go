// Package hip4 provides network-qualified, read-only Hyperliquid outcome data
// and exact decimal calculations. Clients support concurrent reads and share
// configured admission limits. Callers own returned snapshots and synchronize
// mutations of their slices. HTTP settlement reports provide unauthenticated
// observations. The package supports offline trade decoding.
package hip4
