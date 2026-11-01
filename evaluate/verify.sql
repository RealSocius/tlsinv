-- Compares Zeek's JA4 with FoxIO's Python reference per handshake.
-- The reference's get_signature_algorithms can hash signature_algorithms_cert
-- (0x0032) where the spec hashes only signature_algorithms (0x000d); those rows
-- get their own verdict and must still agree on JA4_a and JA4_b (23 chars).

CREATE TEMP TABLE ref AS
  SELECT * FROM read_json_auto('derived/reference/*.json',
    columns = {filename: 'VARCHAR', src: 'VARCHAR', srcport: 'INTEGER', dst: 'VARCHAR', dstport: 'INTEGER', ja4: 'VARCHAR', ja4_r: 'VARCHAR'});
CREATE TEMP TABLE zeek AS
  SELECT filename, "id.orig_h" AS src, "id.orig_p" AS srcport, "id.resp_h" AS dst, "id.resp_p" AS dstport, ja4
  FROM 'derived/ssl.parquet' WHERE ja4 IS NOT NULL;

COPY (
  SELECT filename, src, srcport, dst, dstport, z.ja4 AS zeek_ja4, r.ja4 AS reference_ja4,
         CASE WHEN z.ja4 IS NULL THEN 'reference only'
              WHEN r.ja4 IS NULL THEN 'zeek only'
              WHEN z.ja4 = r.ja4 THEN 'match'
              WHEN split_part(r.ja4_r, '_', 3) LIKE '%0032%'
               AND z.ja4[1:23] = r.ja4[1:23] THEN 'reference defect: signature_algorithms_cert'
              ELSE 'mismatch' END AS verdict
  FROM zeek z FULL JOIN ref r USING (filename, src, srcport, dst, dstport)
  ORDER BY ALL
) TO 'derived/ja4_verify.parquet' (FORMAT parquet);

SELECT verdict, count(*) AS handshakes FROM 'derived/ja4_verify.parquet' GROUP BY ALL ORDER BY ALL;
