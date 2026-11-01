# Ingest

`tlsinv process <run>` runs Zeek with FoxIO's JA4 plugin over every pcap of a
run and collects the TLS handshakes into `derived/ssl.parquet`, one row per
handshake with `ja4`, `ja4s`, `server_name` and the source pcap.

- Zeek and the plugin are pinned in `capture/Dockerfile`; `derived/provenance.json`
  records the build, and a run is never mixed from two builds.
- `-C` disables checksum validation: virtual NICs offload checksums, and Zeek
  would otherwise drop every packet without an error.
- Each pcap is first read through `tcpdump -r`, which stops cleanly at a
  partial last packet. The truncation is written to `derived/ssl/<pcap>.log`.
- While a capture is running, the newest pcap is skipped.

It is safe to repeat; files already processed are kept.
