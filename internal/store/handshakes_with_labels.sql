-- The handshakes with the oracle's process label where a lab run has one.
CREATE TEMP VIEW handshakes AS
  SELECT ssl_handshake.*, labelled.comm AS label
  FROM ssl_handshakes ssl_handshake
  LEFT JOIN (SELECT DISTINCT uid, comm FROM read_parquet('*/' || getvariable('labelled'))) labelled USING (uid);
