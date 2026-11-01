#!/usr/bin/env bash
# Check that a run recorded what it should have, not merely that it ran.
#   evaluate/integrity.sh runs/<run> [expected host IP ...]
#
# Exits non-zero if a checksum fails, an expected host produced no JA4 on a day
# of the run, or the capture has a gap of more than an hour. A running sensor
# can still yield nothing usable (D54), so this counts JA4 per host. Expected
# hosts default to the lab machines in meta.json; a site run passes them.
# Needs ingest/process.sh first.
set -euo pipefail

dir="$(cd "${1:?usage: integrity.sh <run dir> [ip ...]}" && pwd)"
shift
cd "$dir"
[ -f derived/ssl.parquet ] || { echo "$dir: run ingest/process.sh first" >&2; exit 1; }

shasum -a 256 -c --quiet SHA256SUMS || { echo "FAIL checksums" >&2; exit 1; }

if [ $# -gt 0 ]; then printf '%s\n' "$@"; else jq -r '.machines[].ip' meta.json; fi \
  | jq -R -s 'split("\n") | map(select(length > 0) | { ip: . })' > derived/expected.json

duckdb <<'SQL'
CREATE TEMP TABLE expected AS SELECT * FROM read_json_auto('derived/expected.json');
CREATE TEMP TABLE ssl AS SELECT "id.orig_h" AS ip, to_timestamp(ts) AS t, ja4 FROM 'derived/ssl.parquet';
CREATE TEMP TABLE days AS
  SELECT unnest(generate_series(min(t)::DATE, max(t)::DATE, INTERVAL 1 DAY))::DATE AS day FROM ssl;

-- Every expected host on every day of the run, zero included: a missing row is
-- exactly the failure this check exists for.
CREATE TEMP TABLE per_host_day AS
  SELECT e.ip, d.day, count(s.ja4) AS ja4_records
  FROM expected e CROSS JOIN days d
  LEFT JOIN ssl s ON s.ip = e.ip AND s.t::DATE = d.day
  GROUP BY ALL;

CREATE TEMP TABLE gaps AS
  SELECT prev AS from_t, t AS to_t FROM (SELECT t, lag(t) OVER (ORDER BY t) AS prev FROM ssl)
  WHERE t - prev > INTERVAL 1 HOUR;

CREATE TEMP TABLE volume AS
  SELECT count(*) AS pcaps, round(sum(size) / 1e6, 1) AS mb FROM read_blob('raw/**/*.pcap');

SELECT 'hosts expected' AS check, count(*)::VARCHAR AS value FROM expected
UNION ALL SELECT 'days', count(*)::VARCHAR FROM days
UNION ALL SELECT 'host-days without JA4', count(*)::VARCHAR FROM per_host_day WHERE ja4_records = 0
UNION ALL SELECT 'gaps over 1 h', count(*)::VARCHAR FROM gaps
UNION ALL SELECT 'pcap volume', pcaps || ' files, ' || mb || ' MB' FROM volume
UNION ALL SELECT 'MB per host-day', round(mb / (SELECT count(*) FROM per_host_day), 2)::VARCHAR FROM volume;

SELECT * FROM per_host_day WHERE ja4_records = 0 ORDER BY ALL;
SELECT * FROM gaps ORDER BY ALL;
COPY (SELECT * FROM per_host_day ORDER BY ALL) TO 'derived/per_host_day.parquet' (FORMAT parquet);
COPY (SELECT * FROM gaps) TO 'derived/gaps.parquet' (FORMAT parquet);
SQL

failures="$(duckdb -noheader -list -c "SELECT (SELECT count(*) FROM 'derived/per_host_day.parquet' WHERE ja4_records = 0) + (SELECT count(*) FROM 'derived/gaps.parquet')")"
[ "$failures" = 0 ] || { echo "FAIL $failures integrity findings" >&2; exit 1; }
echo OK
