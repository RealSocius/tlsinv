#!/usr/bin/env bash
# Label a lab run's handshakes with the process that opened them and report
# what could not be labelled.
#   evaluate/label.sh runs/<run>
#
# Writes derived/labelled.parquet (uid, host, ja4, ja4s, server_name, comm) and
# derived/unlabelled.parquet. Needs ingest/process.sh first.
set -euo pipefail

dir="$(cd "${1:?usage: label.sh <run dir>}" && pwd)"
cd "$dir"
[ -f derived/ssl.parquet ] || { echo "$dir: run ingest/process.sh first" >&2; exit 1; }

jq -c '.machines[] | { host: .name, ip }' meta.json > derived/machines.json

# OrbStack machines share one kernel, so an oracle may also record the
# connections of its neighbours; DISTINCT folds the copies. The join key is the
# four-tuple within a few seconds, never the file the record came from.
duckdb <<'SQL'
CREATE TEMP TABLE machines AS SELECT * FROM read_json_auto('derived/machines.json');
CREATE TEMP TABLE ssl AS SELECT * FROM 'derived/ssl.parquet';
CREATE TEMP TABLE oracle AS
  SELECT DISTINCT ts, saddr, sport, daddr, dport, pid, comm
  FROM read_json_auto('raw/*.oracle.json', union_by_name = true);

CREATE TEMP TABLE joined AS
  SELECT s.uid, m.host, s.ja4, s.ja4s, s.server_name, o.comm
  FROM ssl s
  JOIN machines m ON m.ip = s."id.orig_h"
  LEFT JOIN oracle o
    ON o.saddr = s."id.orig_h" AND o.sport = s."id.orig_p"
   AND o.daddr = s."id.resp_h" AND o.dport = s."id.resp_p"
   AND abs(o.ts - s.ts) < 5;

-- One handshake, two different processes: the label is contradictory and the
-- record is unusable, not silently assigned to either.
CREATE TEMP TABLE ambiguous AS
  SELECT uid FROM joined WHERE comm IS NOT NULL GROUP BY uid HAVING count(DISTINCT comm) > 1;

COPY (SELECT DISTINCT uid, host, ja4, ja4s, server_name, comm FROM joined
      WHERE comm IS NOT NULL AND uid NOT IN (SELECT uid FROM ambiguous)
      ORDER BY ALL)
  TO 'derived/labelled.parquet' (FORMAT parquet);
COPY (SELECT DISTINCT uid, host, ja4, server_name,
             CASE WHEN uid IN (SELECT uid FROM ambiguous) THEN 'ambiguous' ELSE 'no oracle record' END AS reason
      FROM joined WHERE comm IS NULL OR uid IN (SELECT uid FROM ambiguous)
      ORDER BY ALL)
  TO 'derived/unlabelled.parquet' (FORMAT parquet);

SELECT count(*) AS handshakes,
       count(*) FILTER (WHERE uid NOT IN (SELECT uid FROM 'derived/unlabelled.parquet')) AS labelled,
       round(100.0 * labelled / handshakes, 1) AS coverage_pct
FROM (SELECT DISTINCT uid FROM joined);
SELECT * FROM 'derived/unlabelled.parquet';
SQL
