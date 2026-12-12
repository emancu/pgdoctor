-- name: TLSKeyExchange :one
-- PostgreSQL 18 renamed ssl_ecdh_curve to ssl_groups.
SELECT
  current_setting('ssl')::text AS ssl
  , coalesce(current_setting('ssl_groups', true), current_setting('ssl_ecdh_curve'))::text AS groups
  , current_setting('ssl_min_protocol_version')::text AS min_protocol;
