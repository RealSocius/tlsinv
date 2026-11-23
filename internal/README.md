# internal

Backend for the CLI and the terminal UI. Only `tui` has UI code, so another
front end can use the same packages. Commands and flags:
[root README](../README.md#commands).

| Package | Does |
|---|---|
| `server` | `config.yaml`, ssh connection, `server test/deploy/start/stop/status/sync/remove`, relay between servers |
| `pipeline` | the steps after recording (process, label, verify, integrity), run state, on whichever server holds the run |
| `store` | inventory, edges, handshakes, read from a server's `derived/` tables (local runs or sync cache) |
| `topology` | edges, classification rules, priority, graph output (Mermaid, DOT); no I/O |
| `live` | follows `live/**/ssl.log` of recording runs, locally or over ssh |
| `tui` | the terminal UI |
| `tool/docker` | image names, build, one container per batch of pcaps |
| `tool/duckdb` | DuckDB queries inside a run directory |
| `tool/shell` | external command execution |

## Servers

A `local` server is a runs directory on this machine. An `ssh` server is
reached through `~/.ssh/config` (jump hosts and connection sharing apply);
every remote command runs as `sudo -n` with `TLSINV_RUNS` set to the server's
`runs`.

| Command | Does on the server |
|---|---|
| `server test` | read-only checks: reachable, passwordless sudo, free disk, tlsinv, interface, networks, bpftrace (oracle), tcpdump and systemd-run (native) or Docker, internet, DuckDB, sensor image, sensor status |
| `server deploy` | installs the linux/amd64 binary to `/opt/tlsinv/tlsinv`; unless native: pinned DuckDB to `/opt/tlsinv/duckdb`, and builds the sensor image if missing |
| `server start` | `capture start` with the config's interface, networks, rotate, sample, native, oracle |
| `server stop`, `server status` | `capture stop`, `capture status` |
| `server sync` | `process` every run, then copy the cached files below into the local cache |
| `server remove` | stops the sensor, removes the images and `/opt/tlsinv`; runs stay |

The TUI's Servers tab does the same with `t`, `D`, `s`, `x`, `y`.

### Sync cache

Raw data never leaves an ssh server. `~/.cache/tlsinv/<server>/<run>/` holds:

| File | From |
|---|---|
| `meta.json`, `RECORDING` | the run |
| `derived/ssl.parquet`, `labelled.parquet`, `ja4_verify.parquet`, `coverage.parquet`, `capture_loss.parquet`, `per_host_day.parquet`, `gaps.parquet`, `provenance.json` | the run's `derived/` |
| `.pcaps` | number of pcaps on the server |

- Runs that stopped recording on the server lose their `RECORDING` marker
  in the cache too.
- A run without pcaps or records (an aborted start) is skipped; any other
  processing failure fails the sync with the run's last error line.

### Native capture host

A host that should run nothing but tcpdump (a hypervisor carrying other
machines' traffic) sets `capture.native: true` and `processing: <server>`:

```yaml
  - name: <capture-host>
    connection: { type: ssh, target: <ssh-host> }
    runs: /var/lib/tlsinv/runs
    capture: { interface: br0, rotate: 5m, native: true }
    processing: <processing-server>
```

On `server sync`:

1. The capture host seals its completed pcaps (`run seal-completed`).
2. Files listed in its `SHA256SUMS` that the processing server lacks are
   streamed through this machine, never stored here; `meta.json`,
   `SHA256SUMS` and the `RECORDING` state are copied every time.
3. The processing server runs `sha256sum -c` on every run; any mismatch
   fails the sync.
4. The processing server processes; its tables are cached as above.

- No Zeek runs on a native host: no records, no Live tab, data lags by the
  rotation interval.
- Sampling is rejected for native capture.

## Pipeline state

A run's state in the TUI: `recording` (`RECORDING` present), `aborted`
(`meta.json` has `aborted`), else `sealed`. A step counts as done when its
output exists:

| Step | Output |
|---|---|
| process | `derived/ssl.parquet` |
| label | `derived/labelled.parquet` |
| verify | `derived/ja4_verify.parquet` |
| integrity | `derived/per_host_day.parquet` |

`integrity` on a `site` run from the TUI expects the addresses under the
server's `hosts`, and fails if none are named.
