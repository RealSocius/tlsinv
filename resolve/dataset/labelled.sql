SELECT s.ts, l.host, s.ja4, coalesce(s.ja4s, '') AS ja4s,
  CAST(s."id.resp_p" AS VARCHAR) AS port, coalesce(s.server_name, '') AS sni, l.comm
FROM read_parquet(getvariable('ssl')) s
JOIN read_parquet(getvariable('labelled')) l USING (uid)
WHERE s.ja4 IS NOT NULL
ORDER BY s.ts, s.uid
