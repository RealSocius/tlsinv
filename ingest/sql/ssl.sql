-- ssl.parquet from the view handshakes.
-- Zeek writes an ssl record without JA4 when it saw the connection's TLS but
-- not its ClientHello: no fingerprint, so NULL like a connection without TLS.
COPY (
  SELECT * REPLACE (nullif(ja4, '') AS ja4)
  FROM handshakes)
  TO 'derived/ssl.parquet' (FORMAT parquet);
