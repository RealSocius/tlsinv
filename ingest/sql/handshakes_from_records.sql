-- The handshakes of a run with records; needs records.sql.
CREATE TEMP VIEW handshakes AS SELECT * FROM records('ssl');
