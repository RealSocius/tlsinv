-- records(stream) reads one stream of the sensor's records; filename keeps the
-- record file, such as go-26/ssl.20261105T212500Z, next to every row.
CREATE TEMP MACRO records(stream) AS TABLE
  SELECT * REPLACE (regexp_extract(filename, 'raw/zeek/(.+)\.log\.gz$', 1) AS filename)
  FROM read_json_auto('raw/zeek/**/' || stream || '.*.log.gz', filename = true, union_by_name = true);
