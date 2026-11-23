SELECT (SELECT count(*) FROM read_parquet(getvariable('per_host_day')) WHERE ja4_records = 0) || ' host-days without JA4 · ' ||
       (SELECT count(*) FROM read_parquet(getvariable('gaps'))) || ' gaps';
