-- The handshakes when no run has oracle labels yet.
CREATE TEMP VIEW handshakes AS
  SELECT *, NULL::VARCHAR AS label FROM ssl_handshakes;
