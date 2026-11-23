# capture

Runs the passive sensor: Zeek reads the interface live on every port, tcpdump
records TCP/443 pcaps, both rotated together. Commands and flags:
[root README](../README.md#commands). Paths: [run layout](../run/README.md#layout).

| Package | Contents |
|---|---|
| `capture` | `Start`, `StartAll`, `Refresh`, `Stop`, `Status` |
| `capture/model` | `SensorOptions`, `PcapSample`, `RunMetadata` |
| `capture/lifecycle` | sensor kinds (container, native), start, refresh, stop, oracle |
| `capture/container` | sensor container, `sensor.sh`, `sensor.zeek`, `Dockerfile` |
| `capture/dockernet` | Docker network lookup and inspection |
| `capture/systemd` | transient units |
| `capture/attribution` | oracle: process per connection, via bpftrace |

| Input | Output |
|---|---|
| interface, or `docker:<network glob>` | `raw/zeek/[<sensor>/]<stream>.<UTC open>.log.gz` (`ssl`, `http`, `capture_loss`), sealed when processed |
| | `raw/pcap/[<sensor>/]<UTC>.pcap`, full frames, TCP/443, all the time or in sample windows |
| | `live/[<sensor>/]*.log`: Zeek's open logs, for the Live tab; never sealed |
| | `raw/zeek/[<sensor>/]sensor.zeek`, sealed at start |
| Docker networks | `raw/containers.<UTC>.json`, `raw/images.<UTC>.jsonl` at start, every rotation, stop |
| `--oracle` | `raw/<hostname>.oracle.json`, `live/oracle.err` |
| | `meta.json` (site run), `RECORDING` |

## Modes

| Mode | How | Sees |
|---|---|---|
| host | the machine's NIC | its own traffic |
| bridge | a hypervisor bridge or mirror port | every host crossing it |
| Docker network | `docker:<glob>`, records the network's bridge | containers under their own addresses, before NAT |
| native | `--native`: the host's tcpdump as systemd unit `tlsinv-capture`, no Docker | pcaps only, no records, no live view |

- JA4 comes from the ClientHello, so host and bridge mode give the same
  fingerprint.
- Sensor container `tlsinv-sensor` (`tlsinv-sensor-<name>` per sensor of a
  shared run), `--restart unless-stopped`, host network.
- Without `--into` the sensor opens its own `site` run. `--into <run> --as
  <name>` records into an open run (see `run open`), in subdirectories
  `<name>`.
- Several interfaces, `docker:` specs or `--oracle`: one site run, one sensor
  per interface, named after the interface or the network.
- `docker:<glob>` must match exactly one bridge network at start. A
  transient timer `tlsinv-refresh` runs `capture refresh` every rotation:
  maps containers again, starts a sensor for a newly matching network
  (blue/green), stops the sensor of a vanished one.
- `--oracle` runs `tlsinv oracle` as transient unit `tlsinv-oracle`,
  restarted on exit.

## Sampling

`--sample-every 1h --sample-for 5m`: pcaps in one window per interval,
aligned to UTC, at an offset drawn anew per interval (a fixed phase could
coincide with hourly jobs). Records always cover everything. The windows
recorded are the pcap file names.

Why records and sampled pcaps:

- Records are what was seen, every port, small enough for weeks.
- Pcaps let `verify` recompute fingerprints with another implementation and
  measure what the records missed in the same windows.
- Full pcaps of a busy bridge do not fit on disk for weeks. A BPF filter for
  handshake packets only is no alternative: it drops ClientHellos split over
  two TCP segments.

## Failure behaviour

- Refused at start: a sensor already running; `--rotate` under 1 s;
  `--sample-for` not shorter than `--sample-every`; `--native` with
  sampling; `--native` or `--into` with several interfaces; `--into` without
  `--as` or into a run not open for recording; sensor image missing (`tlsinv
  build`); no VCS stamp.
- Crash: Docker (or systemd for native) restarts the sensor. Zeek's open log
  becomes `<stream>.<last write>-unrotated.log.gz`, tcpdump opens a new
  file. The gap shows in the file names.
- `capture stop`: SIGTERM with 30 s grace, so the last pcap is complete and
  open logs become `-unrotated` records. Runs a sensor opened itself get a
  final container map and are sealed; a shared run ends with `run seal`.
- SIGKILL: partial last packet (handled and reported by `process`), records
  of the open interval lost.
- A network removed while recording is left out of later container maps,
  with a warning.
