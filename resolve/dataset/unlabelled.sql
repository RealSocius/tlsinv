SELECT ts, "id.orig_h" AS host, ja4, coalesce(ja4s, '') AS ja4s,
  CAST("id.resp_p" AS VARCHAR) AS port, coalesce(server_name, '') AS sni
FROM read_parquet(getvariable('ssl'))
WHERE ja4 IS NOT NULL
QUALIFY row_number() OVER (
  PARTITION BY "id.orig_h", floor(ts / getvariable('window_seconds')::DOUBLE), ja4, ja4s, "id.resp_p", server_name
  ORDER BY ts, uid
) = 1
ORDER BY ts, uid
