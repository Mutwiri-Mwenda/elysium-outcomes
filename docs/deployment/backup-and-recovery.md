# Single writer recovery

Mount /data only. History retains up to 32 markets, 2048 points per series, 30 days, 1 MiB per file and 32 MiB total. Signals retain 96 entries with seven-day retention and an 8 MiB ledger bound. Start with 0.5 GB or more for temporary files and recovery. Alert at 70% volume use. Cache is volatile (64 entries and 8 MiB) and needs no backup. No production execution journal exists.

Drain the sole instance and wait for shutdown before a daily snapshot or migration. Preserve both history and signals, modes and UID 10001. Encrypt backups separately, record image digest, UTC time and checksums and keep seven daily and four weekly copies. Test a restore monthly on an isolated volume. Provider snapshot availability and cost need confirmation.

Stop writers before restoring. Preserve suspect bytes separately, verify checksums, restore matching directories to a new volume and check ownership. Start one instance and compare readiness, last scan, history timestamps and persistence errors with the backup manifest. If ownership locks, schema checks or atomic file recovery fail, stop and investigate. Do not discard damaged files or bypass locks. Gaps remain gaps. Local financial journal recovery is separate and requires original-provider reconciliation before any further action.

Filesystem locking and atomic replacement suit one writer. Multiple replicas would duplicate scanner and upstream budgets. Before scaling introduce durable transactional coordination for writers and shared admission and subscription ownership. Evaluate PostgreSQL for concurrent durable records and Redis only for demonstrated shared caching or admission demand.
