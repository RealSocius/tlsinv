#!/usr/bin/env bash
# Recompute every JA4 of a run with an independent implementation and compare.
#   evaluate/verify_ja4.sh runs/<run>
#
# Exits non-zero on any disagreement or on a handshake only one side saw, with
# one exception: the reference's get_signature_algorithms can hash
# signature_algorithms_cert (0x0032) where the spec hashes only
# signature_algorithms (0x000d). Those rows get their own verdict and must still
# agree on JA4_a and JA4_b.
# Writes derived/ja4_verify.parquet. Needs ingest/process.sh first.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
dir="$(cd "${1:?usage: verify_ja4.sh <run dir>}" && pwd)"
cd "$dir"
[ -f derived/ssl.parquet ] || { echo "$dir: run ingest/process.sh first" >&2; exit 1; }

docker build -q -t tlsinv-verify "$here/verify" >/dev/null
mkdir -p derived/reference
for p in $(cd derived/ssl && ls *.json | sed 's/\.json$//'); do
  pcap="raw/$p.pcap"; [ -f "$pcap" ] || pcap="raw/pcap/$p.pcap"
  out="derived/reference/$p.json"
  [ -f "$out" ] || docker run --rm -v "$dir/$pcap:/in.pcap:ro" tlsinv-verify /in.pcap -J --ja4 \
    | jq -c --arg f "$p" 'select(has("JA4.1")) | { filename: $f, src, srcport: (.srcport | tonumber), dst, dstport: (.dstport | tonumber), ja4: .["JA4.1"], ja4_r: .["JA4_r.1"] }' > "$out.tmp" && mv "$out.tmp" "$out"
done

duckdb <<'SQL'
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
SQL

bad="$(duckdb -noheader -list -c "SELECT count(*) FROM 'derived/ja4_verify.parquet' WHERE verdict NOT IN ('match', 'reference defect: signature_algorithms_cert')")"
[ "$bad" = 0 ] || { duckdb -c "SELECT * FROM 'derived/ja4_verify.parquet' WHERE verdict NOT IN ('match', 'reference defect: signature_algorithms_cert')"; exit 1; }
