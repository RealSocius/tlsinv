# run

The on-disk layout of a recording; the only package that knows it. Commands:
[root README](../README.md#commands).

## Layout

`$TLSINV_RUNS/<UTC start>-<profile>/`, e.g. `20261015T223818Z-site`.
`<UTC>` is `YYYYMMDDTHHMMSSZ`.

```
<run>/
  meta.json                         recorder, start, tlsinv commit and dirty flag, interface(s), image, host, kernel
  SHA256SUMS                        sha256 of every sealed file, relative paths (`shasum -c` from <run>)
  RECORDING                         present while sensors write
  raw/
    <host>.pcap                     legacy lab runs: one pcap per machine
    <host>.oracle.json              oracle: one JSON line per TCP connection
    containers.<UTC>.json           `docker network inspect` of the recorded networks
    images.<UTC>.jsonl              name, image, id, created of every container on the host
    pcap/<UTC>.pcap                 TCP/443 pcaps, one sensor
    pcap/<sensor>/<UTC>.pcap        one subdirectory per sensor of a shared run
    zeek/sensor.zeek                the Zeek policy the sensor ran with
    zeek/<stream>.<UTC open>.log.gz                 rotated records: ssl, http, capture_loss
    zeek/<stream>.<UTC last write>-unrotated.log.gz record open at stop or crash
    zeek/<sensor>/...               same, per sensor
  live/
    *.log                           Zeek's open logs, seconds old
    <sensor>/*.log                  per sensor
    oracle.err                      oracle stderr
  derived/
    provenance.json                 sensor image id, Zeek and plugin versions
    ssl.parquet                     one row per handshake
    pcap_ssl.parquet                Zeek with the JA4 plugin over the pcaps
    http.parquet                    cleartext HTTP requests with JA4H
    capture_loss.parquet            Zeek's capture loss per interval
    ssl/<name>.json                 Zeek ssl log of one pcap
    ssl/<name>.log                  remarks: truncation, connections without TLS
    machines.json                   host, ip, validity window, as used by label
    labelled.parquet                uid, host, ja4, ja4s, server_name, comm
    unlabelled.parquet              handshakes without a label, and why
    reference/<name>.json           FoxIO Python reference JA4 per pcap
    tshark/<name>.csv               Wireshark dissector JA4 per pcap
    ja4_verify.parquet              Zeek vs reference, per handshake
    ja4_tshark.parquet              Zeek vs dissector, per handshake and JA4 part
    coverage.parquet                records vs pcaps
    expected.json                   expected host addresses for integrity
    per_host_day.parquet            JA4 count per expected host and day
    gaps.parquet                    gaps over 1 h
    resolve/<name>/                 one directory per resolver result, below
  derived.replaced-<UTC>/           previous derived/, kept by `process --rebuild`
```

`<name>` of a pcap: `raw/<host>.pcap` → `<host>`, `raw/pcap/<UTC>.pcap` →
`<UTC>`, `raw/pcap/<sensor>/<UTC>.pcap` → `<sensor>_<UTC>`.

### derived/resolve/

| Directory | Written by | Files |
|---|---|---|
| `<split>-<level>[-without-<class>]…[-alpha-<α>][-by-host]` | `resolve` | `config.json`, `model.json`, `predictions`, `calibration`, `metrics`, `reliability`, `coverage` `.parquet` |
| `test-<model run>-<model dir>[-by-host]` | `resolve apply --stacks` | `config.json` and the five Parquet files |
| `apply-<model run>-<model dir>` | `resolve apply` | `config.json`, `predictions.parquet` |

- `config.json`: every parameter, the tlsinv commit, part sizes, fitted α,
  weights and calibrators.
- `model.json`: the fit and calibration observations; `apply` refits from
  them.

## Profiles

| Profile | Opened by | meta.json from |
|---|---|---|
| `site` | `capture start` | the sensor |
| any | `run open <profile> <meta.json>` | the recorder's file; tlsinv adds `id`, `profile`, `started`, `tlsinv`. Lab runs list `machines` (`name`, `ip`, `release`) here |

## Sealing

Sealing appends a file to `SHA256SUMS` and makes it read-only. Already listed
files are skipped.

| When | Sealed |
|---|---|
| site run opens | `meta.json` |
| sensor starts | `raw/zeek/[<sensor>/]sensor.zeek` |
| `process`, `run seal-completed` | completed pcaps and `.log.gz` records |
| `capture stop` (run it opened), `run seal` | `meta.json` and everything under `raw/`; removes `RECORDING` |

- While `RECORDING` exists, the newest pcap of each sensor directory is still
  being written and is neither processed nor sealed. A `.log.gz` record is
  always complete.
- `derived/` and `live/` are never sealed. `derived/` can be deleted and
  rebuilt with `process`.

## Failure behaviour

- A run directory is never reused: opening one whose name exists fails.
- Opening a run fails without a VCS stamp in the binary.
- `<run>` matching no run or several runs fails and names them.
- Regular files only: a directory named like a pcap or record is ignored.
- `integrity` fails on any file whose checksum no longer matches.
