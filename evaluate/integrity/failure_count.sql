-- Host-days without JA4 plus gaps over an hour, from integrity.sql's tables.
SELECT (SELECT count(*) FROM 'derived/per_host_day.parquet' WHERE ja4_records = 0) + (SELECT count(*) FROM 'derived/gaps.parquet');
