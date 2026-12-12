# PostgreSQL Version Check

Checks the PostgreSQL version against end of life. By default it warns below PostgreSQL 16 and fails below PostgreSQL 15. Both versions can be set, down to the minor version (see Configuration).

## Purpose

`pg-version` answers one question: does the PostgreSQL project still support this version? The defaults follow the [PostgreSQL versioning policy](https://www.postgresql.org/support/versioning/): FAIL for a major version that gets no more fixes, and WARN for the next major version to reach end of life.

`pg-version` is not a tool for upgrade policy. An organization target, such as "every server on 18.7 by a given date", needs a deadline and an owner. This check has no deadline: a threshold above end of life makes servers FAIL today, with no date to plan against. Put such a target in a check of your own (see [Contrib Checks](https://github.com/emancu/pgdoctor/blob/master/AGENTS.md#consumer-pattern-contrib-checks)).

## What it checks

- PostgreSQL major and minor version, read from `server_version_num`
- WARN below `warn_below` (default 16)
- FAIL below `fail_below` (default 15)

PostgreSQL 14.25, released on 12 November 2026, is the final release of PostgreSQL 14 ([versioning policy](https://www.postgresql.org/support/versioning/)). PostgreSQL 14 gets no more security fixes, so the default fails below 15.

## Why it matters

Running outdated PostgreSQL versions poses serious risks:
- **Security vulnerabilities**: Older versions lack critical security patches
- **Missing features**: Newer versions provide essential performance improvements
- **Support lifecycle**: Unsupported versions receive no bug fixes or updates
- **Infrastructure compatibility**: Modern tools and extensions require recent versions

Each major version adds features that modern infrastructure relies on, for example:
- **Faster WAL decoding**: Improves CDC pipeline performance
- **Replication slots from replicas**: Enables high-availability architectures
- **Enhanced logical replication**: Supports IDENTITY REPLICA FULL for better data integrity
- **Performance improvements**: Query optimization and resource management
- **Better monitoring**: Improved observability and diagnostic tools

Minor versions carry only bug and security fixes, so an old minor version misses those fixes for no gain.

Staying on old versions leads to:
- Accumulating technical debt
- Increasingly difficult and risky upgrades
- Security compliance issues
- Performance degradation compared to modern versions

## Configuration

| Key | Description | Default |
|-----|-------------|---------|
| `warn_below` | Version below which the check is WARN | `16` |
| `fail_below` | Version below which the check is FAIL | `15` |

Each value is a major version such as `15` or a major and minor version such as `18.6`. PostgreSQL has no patch version, so a value such as `18.6.1` is an error. `warn_below` must not be lower than `fail_below`. Quote a version with a minor part: other YAML tools read `18.10` as the number `18.1`.

```yaml
pg-version:
  warn_below: "18.6"
  fail_below: "17"
```

## How to Fix

### For `pg-version`

Upgrade PostgreSQL using your preferred upgrade strategy:

1. **Review**: Check the [PostgreSQL release notes](https://www.postgresql.org/docs/release/) for your target version

2. **Minor version upgrade**, such as 18.5 to 18.6: install the new binaries and restart, or apply the minor version upgrade of your managed service (for example an RDS engine minor version upgrade). A minor upgrade needs no `pg_upgrade` and no dump and restore.

3. **Major version upgrade options**:
   - **pg_upgrade**: In-place major version upgrade (requires downtime)
   - **Logical replication**: Set up replication to a new version instance for zero-downtime migration
   - **Managed service tools**: Use your cloud provider's upgrade tooling (e.g., AWS RDS, GCP Cloud SQL)

4. **Monitor** application behavior after upgrade

### Pre-Upgrade Checklist

Before upgrading:
- [ ] Review [PostgreSQL release notes](https://www.postgresql.org/docs/release/) for your versions
- [ ] Check application compatibility with PG15/16/17/18
- [ ] Review extension compatibility (PostGIS, pgvector, etc.)
- [ ] Verify replication setup will work with new version
- [ ] Plan maintenance window (even for zero-downtime upgrades)
- [ ] Prepare rollback plan
- [ ] Remove unnecessary replicas
- [ ] Use the opportunity to change instance size/family

### Post-Upgrade Steps

After upgrading:
1. Verify application functionality
2. Monitor query performance for regressions
3. Check replication lag and slot health

## References

- [PostgreSQL Versioning Policy](https://www.postgresql.org/support/versioning/)
- [PostgreSQL Release Notes](https://www.postgresql.org/docs/release/)
- [pg_upgrade Documentation](https://www.postgresql.org/docs/current/pgupgrade.html)
