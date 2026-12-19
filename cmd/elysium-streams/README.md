# Elysium Streams receiver

This standalone Go command exits before opening storage or a listener unless
`QUICKNODE_STREAMS_ENABLED=true`. It requires server-only `QUICKNODE_STREAM_ID`
and `QUICKNODE_STREAM_TOKEN` (the stream security token). It listens on
`POST http://127.0.0.1:8196/webhooks/quicknode/elysium`. Keep the public
trading API separate. A TLS proxy would need to preserve the signed bytes and headers.

The receiver expects the unfiltered [EVM block dataset](https://www.quicknode.com/docs/streams/data-sources/ethereum-evm)
with full transactions, body metadata, sequential delivery and
[reorg restreaming](https://www.quicknode.com/docs/streams/reorg-handling).
It checks [QuickNode HMAC headers](https://www.quicknode.com/guides/quicknode-products/streams/validating-incoming-streams-webhook-messages)
over decoded JSON with five minutes of clock skew. Limits are 4 MiB compressed and
decoded, 32 blocks, 2,048 transactions per block, 4,096 per batch, four concurrent
requests and ten requests per second with burst eight.

The first signed batch sets the starting height. The receiver pins the stream ID
and expects network label `elysium-mainnet` and chain ID 99901 when supplied.
Confirm Streams availability and the network label against a real delivery before use.
Fixtures model the documented EVM envelope. Signed observations do not establish
chain finality or native HIP-4 activity.

The private bbolt file `.local/elysium-streams/index.db` keeps 512 canonical blocks,
transaction hash lookups and replay state. The last block key and hash are the
checkpoint. Replacement requires a matching [displaced hash](https://www.quicknode.com/docs/streams/data-sources)
and parent. Gaps, inconsistent batches and forks beyond retention return 409.
Backfill missing heights in order. For deeper forks rebuild from an earlier trusted
height in a fresh database, preserving the old file for inspection.
