-- Zeek's capture loss per interval, from the records; needs records.sql.
COPY (SELECT * FROM records('capture_loss')) TO 'derived/capture_loss.parquet' (FORMAT parquet);
