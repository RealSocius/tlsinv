-- Compares Zeek's JA4 with the one Wireshark's TLS dissector computes itself,
-- per handshake and per part (a: protocol, version, counts, ALPN; b: cipher
-- hash; c: extension and signature algorithm hash).

CREATE TEMP TABLE dissector AS
  SELECT regexp_extract(filename, '([^/]+)\.csv$', 1) AS filename,
         coalesce(nullif("ip.src", ''), "ipv6.src") AS src, "tcp.srcport"::INTEGER AS srcport,
         coalesce(nullif("ip.dst", ''), "ipv6.dst") AS dst, "tcp.dstport"::INTEGER AS dstport,
         "tls.handshake.ja4" AS ja4
  FROM read_csv('derived/tshark/*.csv', filename = true, union_by_name = true, all_varchar = true)
  WHERE "tls.handshake.ja4" <> '';
CREATE TEMP TABLE zeek AS
  SELECT filename, "id.orig_h" AS src, "id.orig_p" AS srcport, "id.resp_h" AS dst, "id.resp_p" AS dstport, ja4
  FROM 'derived/pcap_ssl.parquet' WHERE ja4 IS NOT NULL;

COPY (
  SELECT filename, src, srcport, dst, dstport, z.ja4 AS zeek_ja4, d.ja4 AS tshark_ja4,
         CASE WHEN z.ja4 IS NULL THEN 'tshark only' WHEN d.ja4 IS NULL THEN 'zeek only'
              WHEN z.ja4 = d.ja4 THEN 'match' ELSE 'mismatch' END AS verdict,
         split_part(z.ja4, '_', 1) = split_part(d.ja4, '_', 1) AS a_equal,
         split_part(z.ja4, '_', 2) = split_part(d.ja4, '_', 2) AS b_equal,
         split_part(z.ja4, '_', 3) = split_part(d.ja4, '_', 3) AS c_equal
  FROM zeek z FULL JOIN (SELECT DISTINCT * FROM dissector) d USING (filename, src, srcport, dst, dstport)
  ORDER BY ALL
) TO 'derived/ja4_tshark.parquet' (FORMAT parquet);

SELECT verdict, count(*) AS handshakes,
       count(*) FILTER (WHERE a_equal) AS a_equal, count(*) FILTER (WHERE b_equal) AS b_equal, count(*) FILTER (WHERE c_equal) AS c_equal
FROM 'derived/ja4_tshark.parquet' GROUP BY ALL ORDER BY ALL;
