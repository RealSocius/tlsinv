-- Expected hosts per day, gaps and volume of one run.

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
