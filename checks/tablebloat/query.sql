-- name: TableBloat :many
-- Heap bloat estimate from pg_class and pg_stats, compared with the size after a rewrite. TOAST is excluded.
WITH RECURSIVE tables AS (
  SELECT
    c.oid
    , n.nspname
    , c.relname
    , c.relpages::bigint AS relpages
    , c.reltuples
    , c.relnatts
    , CURRENT_SETTING('block_size')::bigint AS bs
    , COALESCE(
      (
        SELECT o.option_value::float8::int
        FROM PG_OPTIONS_TO_TABLE(c.reloptions) AS o
        WHERE o.option_name = 'fillfactor'
      )
      , 100
    ) AS fill_factor
  FROM pg_class AS c
  INNER JOIN pg_namespace AS n ON c.relnamespace = n.oid
  WHERE
    c.relkind IN ('r', 'm')
    AND c.relpersistence <> 't'
    AND n.nspname NOT IN ('pg_catalog', 'information_schema', 'pg_toast')
    AND c.reltuples >= 0
    AND c.relpages::bigint >= (SELECT 1024 * 1024 * 1024 / CURRENT_SETTING('block_size')::bigint)
)

-- The aggregate keeps the subquery per table, so pg_stats checks privileges only for candidate tables
, columns AS (
  SELECT
    t.oid
    , col.aligns
    , col.widths
    , col.null_fracs
    , col.has_nulls
    , col.analyzed
  FROM tables AS t
  CROSS JOIN LATERAL (
    SELECT
      -- A varlena under 127 bytes has a 1-byte header and no alignment
      ARRAY_AGG(
        CASE
          WHEN a.attlen = -1 AND s.avg_width < 127 THEN 1
          WHEN a.attalign = 'd' THEN 8
          WHEN a.attalign = 'i' THEN 4
          WHEN a.attalign = 's' THEN 2
          ELSE 1
        END
        ORDER BY a.attnum
      ) AS aligns
      , ARRAY_AGG(s.avg_width ORDER BY a.attnum) AS widths
      , ARRAY_AGG(s.null_frac ORDER BY a.attnum) AS null_fracs
      , BOOL_OR(s.null_frac > 0) AS has_nulls
      -- pg_stats has no row for a column that was never analyzed or that the role cannot SELECT
      , COUNT(s.attname) = COUNT(*) AS analyzed
    FROM pg_attribute AS a
    LEFT JOIN pg_stats AS s
      ON
        t.nspname = s.schemaname
        AND t.relname = s.tablename
        AND a.attname = s.attname
        AND NOT s.inherited
    WHERE a.attrelid = t.oid AND a.attnum > 0 AND NOT a.attisdropped
  ) AS col
)

-- Alignment padding depends on the offset after every earlier column, so the row width is a walk in attnum order
, layout (oid, pos, data_width, aligns, widths, null_fracs) AS (
  SELECT oid, 0, 0::float8, aligns, widths, null_fracs FROM columns WHERE analyzed
  UNION ALL
  SELECT
    oid
    , pos + 1
    , data_width + (1 - null_fracs[pos + 1]) * (
      CEIL(data_width / aligns[pos + 1]) * aligns[pos + 1] - data_width + widths[pos + 1]
    )
    , aligns
    , widths
    , null_fracs
  FROM layout
  WHERE pos < CARDINALITY(aligns)
)

, estimate AS (
  SELECT
    t.nspname
    , t.relname
    , t.relpages
    , t.bs
    -- Heap tuple: MAXALIGN(23-byte header + null bitmap) + MAXALIGN(data) + 4-byte line pointer, with MAXALIGN 8
    , CASE
      WHEN c.analyzed THEN CEIL(t.reltuples / GREATEST(1, FLOOR(
        (t.bs - 24 - t.bs * (100 - t.fill_factor) / 100)
        / (
          CEIL((23 + CASE WHEN c.has_nulls THEN (t.relnatts + 7) / 8 ELSE 0 END) / 8.0) * 8
          + CEIL(l.data_width / 8) * 8
          + 4
        )
      )))::bigint
    END AS expected_pages
  FROM tables AS t
  INNER JOIN columns AS c ON t.oid = c.oid
  LEFT JOIN layout AS l ON t.oid = l.oid AND l.pos = CARDINALITY(l.aligns)
)

SELECT
  (nspname || '.' || relname)::text AS table_name
  , relpages * bs AS heap_bytes
  , (relpages - expected_pages) * bs AS bloat_bytes
  , ROUND(100.0 * (relpages - expected_pages) / relpages, 1) AS bloat_percent
  , EXISTS (SELECT 1 FROM estimate WHERE expected_pages IS NOT NULL) AS any_estimated
FROM estimate
WHERE
  expected_pages IS NULL
  OR (
    (relpages - expected_pages) * bs >= 1024 * 1024 * 1024
    AND 100.0 * (relpages - expected_pages) / relpages >= 30
  )
ORDER BY bloat_bytes DESC NULLS LAST, table_name;
