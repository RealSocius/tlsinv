# Capture

`tlsinv capture start <interface>` runs the sensor container. Two things
record on the same interface:

| | What | Where | Sealed |
|---|---|---|---|
| Zeek, live, every port | one record per TLS handshake (`ssl`), per cleartext HTTP request with its JA4H (`http`) and per interval of capture loss (`capture_loss`), rotated every `--rotate` | `raw/zeek/<stream>.<UTC open>.log.gz` | yes |
| tcpdump | TCP/443, full frames, rotated every `--rotate`; all the time, or with `--sample-every 1h --sample-for 5m` only in windows aligned to UTC | `raw/pcap/<UTC start>.pcap` | yes |
| Zeek's open logs | the same records, seconds old, for the TUI's Live tab | `live/` | no |

Without `--into` the sensor opens its own site run; with
`--into <run> --as <name>` it records into an open shared run, one
subdirectory per sensor.

| Mode | Interface | Sees |
|---|---|---|
| host | the machine's own NIC | that machine's traffic |
| bridge | a hypervisor bridge or mirror port | every host crossing it |

JA4 comes from the ClientHello, so both modes give the same fingerprint.

Why records and pcaps: the records are what was seen, every port, small enough
for weeks. The pcaps let another implementation recompute the fingerprints
(`tlsinv verify`), and in the same windows show whether the records missed
anything. On a busy bridge pcaps of all TCP do not fit on any disk for weeks,
and a filter for handshake packets only loses ClientHellos split over two
segments (`docs/beobachtungen.md` B19 in the thesis).

`raw/zeek/sensor.zeek` is the Zeek policy the sensor ran with, sealed at start.

Failure behaviour:

- A crash: Docker restarts the sensor. Zeek's log still open from before is
  moved into the records as `<stream>.<last write>-unrotated.log.gz`, and
  tcpdump opens a new file. The gap stays visible in the file names.
- `tlsinv capture stop` sends SIGTERM, so the last pcap is complete and the
  open logs become `-unrotated` records. A SIGKILL leaves a partial last
  packet, which `tlsinv process` handles and reports, and loses the records of
  the open interval.
- `--native` runs the host's tcpdump under systemd, without Docker and without
  Zeek: pcaps only, all the time.
