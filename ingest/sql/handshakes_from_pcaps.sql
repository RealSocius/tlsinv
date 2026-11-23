-- The handshakes of a run recorded before the sensor kept records.
CREATE TEMP VIEW handshakes AS SELECT * FROM 'derived/pcap_ssl.parquet';
