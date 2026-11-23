# evaluate

Judges a processed run: labels from the oracle, an independent JA4
recomputation, and the integrity of the recording. Each check is a `.sql`
file next to the code that runs it, run by DuckDB inside the run. Flags:
[root README](../README.md#commands). Paths:
[run layout](../run/README.md#layout).

| Command | Query | Input | Output |
|---|---|---|---|
| `label` | [`labels/label.sql`](labels/label.sql) | `ssl.parquet`, `raw/*.oracle.json`, hosts from `meta.json` `machines` or `raw/containers.*.json` | `machines.json`, `labelled.parquet`, `unlabelled.parquet`, coverage |
| `verify` | [`verification/sql/verify.sql`](verification/sql/verify.sql) | `pcap_ssl.parquet`, pcaps | `reference/<name>.json`, `ja4_verify.parquet` |
| | [`verification/sql/tshark.sql`](verification/sql/tshark.sql) | pcaps | `tshark/<name>.csv`, `ja4_tshark.parquet` |
| | [`verification/sql/coverage.sql`](verification/sql/coverage.sql) | `ssl.parquet` from records, `pcap_ssl.parquet` | `coverage.parquet` |
| `integrity` | [`integrity/integrity.sql`](integrity/integrity.sql) | `SHA256SUMS`, `ssl.parquet`, expected hosts | `expected.json`, `per_host_day.parquet`, `gaps.parquet` |

| Package | Concern |
|---|---|
| [`evaluate.go`](evaluate.go) | facade: `Label`, `Verify`, `Check`, `VerifyDockerfile` |
| [`model/`](model) | `Machine`: a host address and its validity window |
| [`labels/`](labels) | oracle labels, the run's machines, container validity windows |
| [`verification/`](verification) | FoxIO reference and tshark dissector runs, verify failures |
| [`integrity/`](integrity) | `Check`: expected hosts, JA4 per host-day, gaps |
| [`sqlscript/`](sqlscript) | runs an embedded `.sql` script or a count query with DuckDB |

- Label join: four-tuple within 5 s; only handshakes from known host
  addresses within their validity window.
- Container hosts: an address belongs to the container a map shows it with,
  until the next map.
- `verify` runs FoxIO's Python reference on top of tshark in the
  `tlsinv-verify` image ([`verification/Dockerfile`](verification/Dockerfile)), sharing
  no code with the Zeek plugin. Wireshark's own dissector JA4 is a third,
  informative comparison per JA4 part.
- `coverage.sql` runs only when the run has records. It measures loss: a
  handshake missing from the records is live capture loss, one missing from
  a pcap is pcap-side loss. Window edges are not counted.
- `integrity` expected hosts: the arguments, else `meta.json` `machines`, else
  container maps.

## Failure behaviour

`verify` and `integrity` exit non-zero when a run should not be used.

- `label`: no `ssl.parquet`; no oracle records; still recording (oracle
  records are collected at stop); no machines and no container maps.
- `label`: a handshake attributed to two processes is `ambiguous` in
  `unlabelled.parquet`, never assigned to either. An address that changes
  container between two maps is left unlabelled there, with a warning.
- `verify`: no `pcap_ssl.parquet`; any verdict other than `match` or the
  known reference defect; any `mismatch` in `coverage.parquet`.
- Known reference defect, reported under its own verdict: with both
  `signature_algorithms` (0x000d) and `signature_algorithms_cert` (0x0032),
  the reference may hash the latter. The spec, and Zeek, hash only 0x000d.
  JA4_a and JA4_b must still agree.
- `verify`: tshark stops at a partial last packet; that is not a failure, the
  missing handshakes show as `zeek only` in `ja4_tshark.parquet`.
- `integrity`: any checksum mismatch; any expected host with no JA4 on a day
  of the run; any gap over 1 h between handshakes; no expected hosts.
