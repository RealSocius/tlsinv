-- Compares the sensor's live records with Zeek over the pcaps of the same time.
-- A handshake in a pcap missing from the records is live capture loss; one in
-- the records missing from the pcap is loss on the pcap side. Pcaps hold port
-- 443 only, and a window is bounded by its first and last handshake, so the
-- edges of a window are never counted as missing.

CREATE TEMP TABLE pcap AS
  SELECT DISTINCT filename, ts, "id.orig_h" AS src, "id.orig_p" AS srcport, "id.resp_h" AS dst, "id.resp_p" AS dstport, ja4
  FROM 'derived/pcap_ssl.parquet' WHERE ja4 IS NOT NULL;
CREATE TEMP TABLE rec AS
  SELECT DISTINCT ts, "id.orig_h" AS src, "id.orig_p" AS srcport, "id.resp_h" AS dst, "id.resp_p" AS dstport, ja4
  FROM 'derived/ssl.parquet' WHERE ja4 IS NOT NULL;
CREATE TEMP TABLE windows AS SELECT filename, min(ts) AS t0, max(ts) AS t1 FROM pcap GROUP BY ALL;

COPY (
  SELECT DISTINCT p.filename, p.src, p.srcport, p.dst, p.dstport, p.ja4 AS pcap_ja4, r.ja4 AS record_ja4,
         CASE WHEN r.ja4 IS NULL THEN 'missing from records'
              WHEN r.ja4 = p.ja4 THEN 'match'
              ELSE 'mismatch' END AS verdict
  FROM pcap p
  LEFT JOIN rec r ON r.src = p.src AND r.srcport = p.srcport AND r.dst = p.dst AND r.dstport = p.dstport
                 AND abs(r.ts - p.ts) < 5
  UNION ALL
  SELECT DISTINCT w.filename, r.src, r.srcport, r.dst, r.dstport, NULL, r.ja4, 'missing from pcap'
  FROM rec r JOIN windows w ON r.ts BETWEEN w.t0 AND w.t1
  WHERE r.dstport = 443 AND NOT EXISTS (
    SELECT 1 FROM pcap p WHERE p.src = r.src AND p.srcport = r.srcport AND p.dst = r.dst AND p.dstport = r.dstport
                           AND abs(r.ts - p.ts) < 5)
  ORDER BY ALL
) TO 'derived/coverage.parquet' (FORMAT parquet);

SELECT verdict, count(*) AS handshakes FROM 'derived/coverage.parquet' GROUP BY ALL ORDER BY ALL;
