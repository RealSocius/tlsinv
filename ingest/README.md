# ingest

`tlsinv process <run>` turns `raw/` into tables, one row per handshake.
Flags: [root README](../README.md#commands). Paths:
[run layout](../run/README.md#layout).

| Input | Output |
|---|---|
| `raw/zeek/**/ssl.*.log.gz` | `derived/ssl.parquet` |
| pcaps (`raw/*.pcap`, `raw/pcap/**/*.pcap`) | `derived/ssl/<name>.json`, `<name>.log` → `derived/pcap_ssl.parquet` |
| no records (older runs) | `derived/ssl.parquet` from the pcaps |
| `raw/zeek/**/http.*.log.gz` | `derived/http.parquet` |
| `raw/zeek/**/capture_loss.*.log.gz` | `derived/capture_loss.parquet` |
| sensor image | `derived/provenance.json` |

- Seals every input it processes.
- Pcaps go through Zeek and FoxIO's JA4 plugin in the `tlsinv-sensor` image
  (pinned in [`capture/container/Dockerfile`](../capture/container/Dockerfile)), `$TLSINV_WORKERS` at a time.
- `filename` keeps the source next to every row: the record file, or the
  pcap's `<name>`.
- An empty JA4 (TLS seen, ClientHello not) becomes NULL.
- Repeatable: pcaps with `derived/ssl/<name>.json` are skipped; tables are
  rewritten.

## Failure behaviour

- No pcaps and no records: error.
- Recording run before its first rotation: prints "nothing completed yet",
  exit 0.
- Records without any `ssl` stream: error.
- `derived/` built by another sensor image: error. Delete `derived/` or use
  `process --rebuild`; one run never mixes two builds.
- Zeek exits non-zero on a pcap: error with Zeek's message.
- Partial last packet: each pcap is first copied through `tcpdump -r`, which
  stops at it; the raw file stays untouched, the truncation is written to
  `derived/ssl/<name>.log`.
- Pcap with connections but no TLS handshake: remark in `<name>.log`.
- Zeek runs with `-C`: virtual NICs offload checksums, and Zeek would
  otherwise drop every packet without an error.
- While recording, the newest pcap of each sensor is skipped.
