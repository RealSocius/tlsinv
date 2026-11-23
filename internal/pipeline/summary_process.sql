SELECT count(*) || ' handshakes' FROM read_parquet(getvariable('ssl'));
