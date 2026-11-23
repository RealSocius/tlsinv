-- One row per handshake across all processed runs of the server.
-- One connection seen at two capture points of the same run, such as inside a
-- host and on its bridge, is still one handshake.
CREATE TEMP VIEW ssl_handshakes AS
  SELECT regexp_extract(run_path, '([^/]+)/' || getvariable('ssl') || '$', 1) AS run,
         uid,
         to_timestamp(ts) AS handshake_time,
         "id.orig_h" AS ip,
         "id.resp_h" AS dst,
         "id.resp_p" AS port,
         server_name AS sni,
         ja4,
         ja4s,
         version AS tls,
         cipher
  FROM read_parquet('*/' || getvariable('ssl'), filename = 'run_path', union_by_name = true)
  QUALIFY row_number() OVER (PARTITION BY run_path, "id.orig_h", "id.orig_p", "id.resp_h", "id.resp_p" ORDER BY ts) = 1;
