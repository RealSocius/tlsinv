-- Zeek over the pcaps, from derived/ssl/*.json.
-- filename keeps the source pcap next to every record: a lab pcap is named
-- after its machine, a site pcap after its hour.
COPY (
  SELECT * REPLACE (regexp_extract(filename, '([^/]+)\.json$', 1) AS filename, nullif(ja4, '') AS ja4)
  FROM read_json_auto('derived/ssl/*.json', filename = true, union_by_name = true))
  TO 'derived/pcap_ssl.parquet' (FORMAT parquet);
