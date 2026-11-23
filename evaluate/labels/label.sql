-- Labels each handshake with the process that opened it.
--
-- Rules:
--   OrbStack machines share one kernel, so an oracle may also record the
--   connections of its neighbours; DISTINCT folds the copies.
--   The join key is the four-tuple within a few seconds, never the file the record came from.

CREATE TEMP TABLE machines AS
  SELECT * FROM read_json('derived/machines.json', columns = {host: 'VARCHAR', ip: 'VARCHAR', valid_from: 'DOUBLE', valid_to: 'DOUBLE'});
CREATE TEMP TABLE ssl AS SELECT * FROM 'derived/ssl.parquet';
CREATE TEMP TABLE oracle AS
  SELECT DISTINCT ts, saddr, sport, daddr, dport, pid, comm
  FROM read_json_auto('raw/*.oracle.json', union_by_name = true);

CREATE TEMP TABLE joined AS
  SELECT s.uid, m.host, s.ja4, s.ja4s, s.server_name, o.comm
  FROM ssl s
  JOIN machines m ON m.ip = s."id.orig_h"
   AND s.ts >= coalesce(m.valid_from, '-infinity'::DOUBLE) AND s.ts < coalesce(m.valid_to, 'infinity'::DOUBLE)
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
