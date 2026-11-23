-- Handshakes that disagree with the reference, beyond its known defect.
SELECT count(*) FROM 'derived/ja4_verify.parquet' WHERE verdict NOT IN ('match', 'reference defect: signature_algorithms_cert');
