# TLS Key Exchange Check

Checks that the server offers post-quantum TLS key exchange: a hybrid ML-KEM group such as `X25519MLKEM768`, over TLS 1.3.

## What it checks

- `ssl`: TLS is on
- `ssl_groups`: the list contains an ML-KEM group (PostgreSQL 18 and later; `ssl_ecdh_curve` before 18)
- `ssl_min_protocol_version`: `TLSv1.3`

By default a missing ML-KEM group or a TLS minimum below 1.3 is INFO. Set `required: true` to make each of them FAIL.

## Why it matters

An attacker can record TLS traffic today and decrypt it later with a quantum computer ("harvest now, decrypt later"). A hybrid ML-KEM key exchange protects the session keys against that attack, and the classical part (X25519) keeps today's protection.

- ML-KEM groups need PostgreSQL 18 (`ssl_groups`) and a server built with OpenSSL 3.5 or later.
- ML-KEM needs TLS 1.3. A client that connects with TLS 1.2 gets a classical key exchange.
- The client must offer ML-KEM too: libpq with OpenSSL 3.5 or later, or Go 1.24 or later (`crypto/tls` default).
- The server cannot show which group a connection negotiated (`pg_stat_ssl` has no group column). Test a client with `openssl s_client -starttls postgres -groups X25519MLKEM768`.

## Permissions

Only superusers and roles with `pg_read_all_settings` (for example through `pg_monitor`) can read `ssl_groups`. Any other role gets the error `permission denied to examine "ssl_groups"`, and the check reports SKIP.

Grant `pg_read_all_settings` (or `pg_monitor`) to the role that runs pgdoctor:

```sql
GRANT pg_monitor TO pgdoctor;
```

## Configuration

| Key | Description | Default |
|-----|-------------|---------|
| `required` | A missing ML-KEM group, TLS off, or a TLS minimum below 1.3 is FAIL instead of INFO | `false` |

```yaml
tls-key-exchange:
  required: true
```

## How to Fix

### For `tls-key-exchange`

Turn TLS on (`ssl = on`) with a server certificate.

### For `ssl_groups`

1. Upgrade to PostgreSQL 18.
2. Put an ML-KEM group first, and keep a classical group for clients without ML-KEM:

```
ssl_groups = 'X25519MLKEM768:X25519:prime256v1'
```

`ssl_groups` takes effect on a configuration reload (`SELECT pg_reload_conf();`). Only new connections use the new groups.

### For `ssl_min_protocol_version`

Confirm that every client supports TLS 1.3, then set:

```
ssl_min_protocol_version = 'TLSv1.3'
```

### Verify

1. Confirm the server settings:

```sql
SHOW ssl_groups;
SHOW ssl_min_protocol_version;
```

2. Confirm that a TLS 1.3 handshake with ML-KEM succeeds. The handshake fails if the server does not offer the group:

```bash
openssl s_client -connect <host>:5432 -starttls postgres -tls1_3 -groups X25519MLKEM768 </dev/null
```

The `openssl` command needs OpenSSL 3.5 or later.

## References

- [PostgreSQL Documentation: `ssl_groups`](https://www.postgresql.org/docs/current/runtime-config-connection.html#GUC-SSL-GROUPS)
- [PostgreSQL Documentation: `ssl_min_protocol_version`](https://www.postgresql.org/docs/current/runtime-config-connection.html#GUC-SSL-MIN-PROTOCOL-VERSION)
- [PostgreSQL Documentation: Predefined Roles](https://www.postgresql.org/docs/current/predefined-roles.html)
- [RFC 10024: Post-Quantum Traditional (PQ/T) Hybrid Key Agreement Mechanisms for TLS 1.3](https://www.rfc-editor.org/rfc/rfc10024.html)
- [OpenSSL 3.5 release notes](https://openssl-library.org/news/openssl-3.5-notes/)
