SELECT string_agg(handshakes || ' ' || verdict, ' · ' ORDER BY handshakes DESC)
FROM (SELECT verdict, count(*) AS handshakes FROM read_parquet(getvariable('ja4_verify')) GROUP BY verdict);
