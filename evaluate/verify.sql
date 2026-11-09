-- Compares Zeek's JA4 with FoxIO's Python reference per handshake.
-- The reference's get_signature_algorithms can hash signature_algorithms_cert
-- (0x0032) where the spec hashes only signature_algorithms (0x000d); those rows
-- get their own verdict and must still agree on JA4_a and JA4_b (23 chars).

CREATE TEMP TABLE ref AS
  SELECT * FROM read_json_auto('derived/reference/*.json',
    columns = {filename: 'VARCHAR', src: 'VARCHAR', srcport: 'INTEGER', dst: 'VARCHAR', dstport: 'INTEGER', ja4: 'VARCHAR', ja4_r: 'VARCHAR'});
CREATE TEMP TABLE zeek AS
  SELECT filename, "id.orig_h" AS src, "id.orig_p" AS srcport, "id.resp_h" AS dst, "id.resp_p" AS dstport, ja4
  FROM 'derived/pcap_ssl.parquet' WHERE ja4 IS NOT NULL;

-- The reference calls the side it sees first the source. When a pcap starts
-- between a connection's SYN and SYN-ACK, which rotation does, that is the
-- server; Zeek orients by the ClientHello. Such rows are turned around when
-- Zeek has the reverse four-tuple in the same file; the fingerprint must still
-- match.
CREATE TEMP TABLE ref_oriented AS
  SELECT r.filename,
         CASE WHEN fwd.src IS NULL AND rev.src IS NOT NULL THEN r.dst ELSE r.src END AS src,
         CASE WHEN fwd.src IS NULL AND rev.src IS NOT NULL THEN r.dstport ELSE r.srcport END AS srcport,
         CASE WHEN fwd.src IS NULL AND rev.src IS NOT NULL THEN r.src ELSE r.dst END AS dst,
         CASE WHEN fwd.src IS NULL AND rev.src IS NOT NULL THEN r.srcport ELSE r.dstport END AS dstport,
         r.ja4, r.ja4_r
  FROM ref r
  LEFT JOIN zeek fwd ON fwd.filename = r.filename AND fwd.src = r.src AND fwd.srcport = r.srcport
                    AND fwd.dst = r.dst AND fwd.dstport = r.dstport
  LEFT JOIN zeek rev ON rev.filename = r.filename AND rev.src = r.dst AND rev.srcport = r.dstport
                    AND rev.dst = r.src AND rev.dstport = r.srcport;

COPY (
  SELECT filename, src, srcport, dst, dstport, z.ja4 AS zeek_ja4, r.ja4 AS reference_ja4,
         CASE WHEN z.ja4 IS NULL THEN 'reference only'
              WHEN r.ja4 IS NULL THEN 'zeek only'
              WHEN z.ja4 = r.ja4 THEN 'match'
              WHEN split_part(r.ja4_r, '_', 3) LIKE '%0032%'
               AND z.ja4[1:23] = r.ja4[1:23] THEN 'reference defect: signature_algorithms_cert'
              ELSE 'mismatch' END AS verdict
  FROM zeek z FULL JOIN ref_oriented r USING (filename, src, srcport, dst, dstport)
  ORDER BY ALL
) TO 'derived/ja4_verify.parquet' (FORMAT parquet);

SELECT verdict, count(*) AS handshakes FROM 'derived/ja4_verify.parquet' GROUP BY ALL ORDER BY ALL;
