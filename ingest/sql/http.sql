-- The HTTP requests with their JA4H, from the records; needs records.sql.
COPY (
  SELECT * REPLACE (nullif(ja4h, '') AS ja4h)
  FROM records('http'))
  TO 'derived/http.parquet' (FORMAT parquet);
