-- Handshakes with another JA4 in the records than in the pcap.
SELECT count(*) FROM 'derived/coverage.parquet' WHERE verdict = 'mismatch';
