SELECT (SELECT count(DISTINCT uid) FROM read_parquet(getvariable('labelled'))) || ' of ' ||
       (SELECT count(*) FROM read_parquet(getvariable('ssl'))) || ' handshakes labelled';
