# Table Bloat Check

Estimates the heap space that a table rewrite gives back to the operating system.

## What It Checks

The check calculates the size of each heap after a rewrite from catalog statistics: the column widths and null fractions in `pg_stats`, `reltuples`, and the `fillfactor` of the table. It compares that size with `relpages`. The difference is physical bloat: space in the file that only a rewrite gives back.

**Thresholds:** estimated bloat of 1 GiB or more, and 30% of the heap or more.

A table with a heap of 1 GiB or more has no estimate when a column has no `pg_stats` row. The column was never analyzed, or the role cannot read the table.

## Why It Matters

- VACUUM removes dead tuples and marks their space for reuse. The file stays the same size.
- After a large DELETE or UPDATE, the file keeps its size until a rewrite. Sequential scans and backups read the empty pages too, and each page in the buffer cache holds fewer rows.
- A dead-tuple ratio does not show physical bloat. VACUUM removes dead tuples, so a rewrite is not the fix for them. `table-vacuum-health` reports tables where VACUUM does not keep up (`vacuum-stale`).

## How to Fix

### For `table-bloat`

Run `ANALYZE schema.table_name;` and run the check again before you act on an estimate. For a table without an estimate, run `ANALYZE` on it, or give the role that runs pgdoctor `SELECT` on the table (for example with `pg_read_all_data`).

**Plain VACUUM.** Use it when the workload refills the free space. A table with steady UPDATE traffic always keeps some free space, and a rewrite of that space does not last. VACUUM gives back only the empty pages at the end of the table. If the estimate stays the same after VACUUM and the workload does not refill the space, plan a rewrite with pg_repack.

**pg_repack.** It rewrites the table online. It needs the `pg_repack` extension in the database, a primary key or a unique index on NOT NULL columns, and free disk of about 2x the table and its indexes. It takes ACCESS EXCLUSIVE locks for a short time at the start and at the swap. For the whole run it holds SHARE UPDATE EXCLUSIVE, which blocks DDL, VACUUM, autovacuum, and ANALYZE on that table. It writes WAL of about the size of the table and its indexes, so monitor replica lag and logical replication slot lag.

```bash
pg_repack --no-kill-backend --table=schema.table_name dbname
```

`--no-kill-backend` skips the table when pg_repack cannot get a lock in `--wait-timeout` (60 seconds by default). Without it, pg_repack cancels the queries that hold the lock, and then terminates their backends. Add `--no-superuser-check` when the role is the table owner but not a superuser, for example on Amazon RDS.

**VACUUM FULL.** It holds an ACCESS EXCLUSIVE lock for the whole rewrite, so it blocks reads and writes. It needs free disk for a full new copy of the table and its indexes. Do not use it on a live primary for a table with traffic.

**Tables of hundreds of GB or more.** Rewrite one when its scans or its share of the buffer cache suffer, not only to lower the storage bill: many managed services cannot shrink allocated storage in place. If old rows expire, partition the table by time and drop old partitions. That gives the space back without a rewrite.

## Important Considerations

- The estimate includes only the heap. It does not include TOAST tables or indexes. Use `index-bloat` for indexes.
- The inputs are as recent as the last VACUUM or ANALYZE of the table. The check does not see a table that has no size in `pg_class` yet, for example after `pg_upgrade` to PostgreSQL 17 or older. Run `ANALYZE` on the database first.
- The estimate keeps the `fillfactor` free space, because a rewrite keeps it too.
- The estimate is approximate. Confirm it before a costly rewrite, for example with `pgstattuple_approx` from the `pgstattuple` extension. That function reads heap pages, so run it on a replica.
- Rows that existed before `ALTER TABLE ... DROP COLUMN` still store the dropped value. A rewrite removes it, so that space counts as bloat.

## References

- [PostgreSQL Documentation: Recovering Disk Space](https://www.postgresql.org/docs/current/routine-vacuuming.html#VACUUM-FOR-SPACE-RECOVERY)
- [PostgreSQL Documentation: VACUUM](https://www.postgresql.org/docs/current/sql-vacuum.html)
- [PostgreSQL Documentation: `pg_stats`](https://www.postgresql.org/docs/current/view-pg-stats.html)
- [PostgreSQL Documentation: Table-Level Locks](https://www.postgresql.org/docs/current/explicit-locking.html#LOCKING-TABLES)
- [pg_repack](https://reorg.github.io/pg_repack/)

## Related Checks

- `table-vacuum-health` - Dead tuples and vacuum activity per table
- `index-bloat` - B-tree index bloat estimates
- `toast-storage` - TOAST storage usage and TOAST bloat
