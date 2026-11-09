# Ingest

`tlsinv process <run>` builds two tables, one row per handshake with `ja4`,
`ja4s`, `server_name` and the file it came from:

| Table | From | Use |
|---|---|---|
| `derived/ssl.parquet` | the sensor's records (`raw/zeek/**/ssl.*.log.gz`); for a run without records, the pcaps | the handshakes of the run: inventory, labels, integrity |
| `derived/pcap_ssl.parquet` | Zeek with FoxIO's JA4 plugin over every pcap | `tlsinv verify`, which recomputes it independently |

Records of `capture_loss` go to `derived/capture_loss.parquet`.

- Zeek and the plugin are pinned in `capture/Dockerfile`; `derived/provenance.json`
  records the build, and a run is never mixed from two builds.
- `-C` disables checksum validation: virtual NICs offload checksums, and Zeek
  would otherwise drop every packet without an error.
- Each pcap is first read through `tcpdump -r`, which stops cleanly at a
  partial last packet. The truncation is written to `derived/ssl/<pcap>.log`.
- While a capture is running, the newest pcap is skipped. A record is
  complete once it has its `.log.gz` name.

It is safe to repeat; files already processed are kept.
