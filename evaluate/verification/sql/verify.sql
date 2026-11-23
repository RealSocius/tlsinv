-- Compares Zeek's JA4 with FoxIO's Python reference per handshake.
--
-- Known reference defect:
--   get_signature_algorithms can hash signature_algorithms_cert (0x0032), where
--   the spec hashes only signature_algorithms (0x000d).
--   Those rows get their own verdict and must still agree on JA4_a and JA4_b (23 chars).

CREATE TEMP TABLE reference AS
  SELECT * FROM read_json_auto('derived/reference/*.json',
    columns = {filename: 'VARCHAR', src: 'VARCHAR', srcport: 'INTEGER', dst: 'VARCHAR', dstport: 'INTEGER', ja4: 'VARCHAR', ja4_r: 'VARCHAR'});
CREATE TEMP TABLE zeek AS
  SELECT filename, "id.orig_h" AS src, "id.orig_p" AS srcport, "id.resp_h" AS dst, "id.resp_p" AS dstport, ja4
  FROM 'derived/pcap_ssl.parquet' WHERE ja4 IS NOT NULL;

-- Orients the reference's rows like Zeek's.
--
-- Why:
--   The reference calls the side it sees first the source; when a pcap starts
--   between a connection's SYN and SYN-ACK, which rotation does, that is the server.
--   Zeek orients by the ClientHello.
--
-- A row is turned around when Zeek has the reverse four-tuple in the same file;
-- the fingerprint must still match.
CREATE TEMP TABLE reference_oriented AS
  SELECT r.filename,
         CASE WHEN forward.src IS NULL AND reverse.src IS NOT NULL THEN r.dst ELSE r.src END AS src,
         CASE WHEN forward.src IS NULL AND reverse.src IS NOT NULL THEN r.dstport ELSE r.srcport END AS srcport,
         CASE WHEN forward.src IS NULL AND reverse.src IS NOT NULL THEN r.src ELSE r.dst END AS dst,
         CASE WHEN forward.src IS NULL AND reverse.src IS NOT NULL THEN r.srcport ELSE r.dstport END AS dstport,
         r.ja4, r.ja4_r
  FROM reference r
  LEFT JOIN zeek forward ON forward.filename = r.filename AND forward.src = r.src AND forward.srcport = r.srcport
                        AND forward.dst = r.dst AND forward.dstport = r.dstport
  LEFT JOIN zeek reverse ON reverse.filename = r.filename AND reverse.src = r.dst AND reverse.srcport = r.dstport
                        AND reverse.dst = r.src AND reverse.dstport = r.srcport;

COPY (
  SELECT filename, src, srcport, dst, dstport, z.ja4 AS zeek_ja4, r.ja4 AS reference_ja4,
         CASE WHEN z.ja4 IS NULL THEN 'reference only'
              WHEN r.ja4 IS NULL THEN 'zeek only'
              WHEN z.ja4 = r.ja4 THEN 'match'
              WHEN split_part(r.ja4_r, '_', 3) LIKE '%0032%'
               AND z.ja4[1:23] = r.ja4[1:23] THEN 'reference defect: signature_algorithms_cert'
              ELSE 'mismatch' END AS verdict
  FROM zeek z FULL JOIN reference_oriented r USING (filename, src, srcport, dst, dstport)
  ORDER BY ALL
) TO 'derived/ja4_verify.parquet' (FORMAT parquet);

SELECT verdict, count(*) AS handshakes FROM 'derived/ja4_verify.parquet' GROUP BY ALL ORDER BY ALL;
