# tlsinv

Passive asset discovery from TLS metadata. A sensor records JA4+ fingerprints
of observed TLS handshakes; a resolver maps them to software stacks with a
calibrated, measurable confidence. Nothing is sent, scanned or probed.

Status: capture, ingest, labelling, JA4 verification, integrity checks and the
resolver (fit, calibrate, test, apply) work. Label adapters for declared
infrastructure (quality B, see [attribution](capture/attribution/README.md)) do not
exist yet.

A TLS fingerprint identifies the library that produced the handshake, not the
application on top of it. Many programs share one library and one
fingerprint, so tlsinv reports a probability per mapping instead of a single
answer, and measures whether that probability is calibrated.

## Pipeline

```
capture ──raw/──▶ process ──derived/ssl.parquet──▶ label, verify, integrity ──labelled.parquet──▶ resolve
                                                      ▲
attribution (oracle) ───raw/<host>.oracle.json────────┘
                         run: the on-disk layout every step reads and writes
```

| Step | Package | Command | Writes |
|---|---|---|---|
| Capture | [`capture/`](capture/README.md) | `capture start` | `raw/zeek/`, `raw/pcap/`, `live/` |
| Attribution | [`capture/attribution/`](capture/attribution/README.md) | `oracle`, `capture start --oracle` | `raw/<host>.oracle.json` |
| Ingest | [`ingest/`](ingest/README.md) | `process` | `derived/ssl.parquet`, `derived/pcap_ssl.parquet` |
| Evaluate | [`evaluate/`](evaluate/README.md) | `label`, `verify`, `integrity` | `derived/labelled.parquet`, `ja4_verify.parquet`, `coverage.parquet`, … |
| Resolve | [`resolve/`](resolve/README.md) | `resolve`, `resolve apply` | `derived/resolve/<name>/` |
| Runs | [`run/`](run/README.md) | `run`, `runs` | layout, sealing, `SHA256SUMS` |
| Backend, TUI | [`internal/`](internal/README.md) | `tlsinv`, `server`, `inventory`, `graph` | `~/.config/tlsinv/`, `~/.cache/tlsinv/` |

## Install

| Needs | For |
|---|---|
| Go (see `go.mod`) | building |
| Docker | sensor, `process`, `verify`, boosting model |
| DuckDB CLI on `PATH` | every query step |
| bpftrace, root | the oracle only |
| systemd | `--native`, `--oracle`, Docker-network capture |

```sh
go build -o bin/tlsinv ./cmd/tlsinv                                  # stamps the commit
GOOS=linux GOARCH=amd64 go build -o bin/tlsinv-linux-amd64 ./cmd/tlsinv  # for server deploy
bin/tlsinv build                                                     # tlsinv-sensor, tlsinv-verify
```

- Build with `go build` inside the repository. A binary without a VCS stamp
  (`go run`) refuses to record, since a run must name the code that produced it.
- `tlsinv-verify` is also built on first `verify`; `tlsinv-boost` on first
  `resolve`.

## Commands

`<run>` is a run directory, a unique prefix of its id, or `latest`. Runs live
in `$TLSINV_RUNS` (default `./runs`).

| Command | Flags (default) | Does |
|---|---|---|
| `tlsinv` | | terminal UI (only on a terminal; otherwise prints usage) |
| `tlsinv help` | | usage |
| `tlsinv build` | | build the sensor and verify images |
| `tlsinv version` | | commit and dirty flag of this binary |
| `tlsinv server test\|deploy\|start\|stop\|status\|sync\|remove <name>` | | operate an ssh server from the config, see [internal/](internal/README.md#servers) |
| `tlsinv capture start <interface>...` | `--rotate 5m`, `--sample-every 0`, `--sample-for 0`, `--into <run>`, `--as <name>`, `--native`, `--oracle` | start the sensor; `docker:<network>` records a Docker network's bridge; several interfaces share one run |
| `tlsinv capture stop` | | stop every sensor of this host (SIGTERM), seal the runs it opened |
| `tlsinv capture status` | | sensors, restarts, oracle, refresh timer |
| `tlsinv capture refresh` | `--rotate`, `--sample-every`, `--sample-for` | map recorded networks' containers again, follow blue/green switches (run by a timer) |
| `tlsinv oracle` | | one JSON line per TCP connection to stdout (root) |
| `tlsinv run open <profile> <meta.json>` | | open a run several sensors record into |
| `tlsinv run seal <run>` | | seal `meta.json` and `raw/`, end recording |
| `tlsinv run seal-completed <run>` | | seal the pcaps and records a recording run has finished |
| `tlsinv runs` | | list runs |
| `tlsinv process <run>` | `--rebuild` | records and pcaps → `derived/`; `--rebuild` moves the old `derived/` aside first |
| `tlsinv label <run>` | | join handshakes with oracle records |
| `tlsinv verify <run>` | | recompute every JA4 independently, compare records with pcaps |
| `tlsinv integrity <run> [ip...]` | | checksums, expected hosts without JA4, gaps over 1 h |
| `tlsinv resolve <run>` | `--split <yaml>` (required), `--stacks <csv>`, `--level stack\|program` (stack), `--window 10m`, `--resamples 2000`, `--unit observation\|host` (observation), `--seed 1`, `--alpha 0` (0: chosen on the fit part), `--holdout <class,...>` | fit, calibrate and test the resolver |
| `tlsinv resolve apply <result dir> <run>` | `--stacks <csv>`, `--resamples 2000`, `--unit observation`, `--seed 1` | predict a run with a saved model; with `--stacks`, measure it on the run's labels |
| `tlsinv inventory` | | hosts and services of every configured server, as JSON |
| `tlsinv graph` | `--format mermaid\|dot` (mermaid) | who calls whom, internal and external by class |

| Variable | Default | Used by |
|---|---|---|
| `TLSINV_RUNS` | `./runs` | every run command |
| `TLSINV_WORKERS` | all cores | pcaps processed at once in `process`, `verify` |
| `TLSINV_LINUX` | `tlsinv-linux-amd64` next to the binary | `server deploy` |
| `XDG_CONFIG_HOME` | `~/.config` | `tlsinv/config.yaml` |
| `XDG_CACHE_HOME` | `~/.cache` | `tlsinv/<server>/` sync cache, pinned DuckDB download |

## Quickstart

```sh
tlsinv capture start eth0          # prints the run directory
tlsinv capture stop
tlsinv process latest
tlsinv verify latest
tlsinv integrity latest 203.0.113.1
tlsinv runs
```

## Terminal UI

`tlsinv` without arguments. `?` shows the help, `o` the output of the last
action.

| Tab | Shows | Keys |
|---|---|---|
| all | | `tab`/`shift+tab` switch tab, `?` help, `o` last output, `q`/`ctrl+c` quit |
| Servers | servers, their runs and the steps each run went through | `↑↓`/`jk` select, `→`/`←` runs pane, `n` add, `d d` remove from config (runs stay), `t` test, `D` deploy, `s` start, `x` stop, `y` sync (ssh only), `p`/`l`/`v`/`i` process/label/verify/integrity on the selected run, `a` all four |
| Inventory | hosts → connections (callers, then calls by class) → handshakes | `←→`/`hl`/`1 2 3` panes, `↑↓` select, `/` filter, `r` name host, `L` live on/off, `R` reload |
| Live | recording runs, seconds behind: sources → calls → detail, last minute | `space` pause, `c` clear, `←→`/`1 2 3` panes, `↑↓` select |
| Map | who calls whom | `s` live/processed, `↑↓` scroll |

## Configuration

`~/.config/tlsinv/config.yaml`. Missing file: empty config. The TUI writes it
when servers are added or hosts named.

| Field | Meaning |
|---|---|
| `servers[].name` | name used by `tlsinv server` and the TUI |
| `servers[].connection.type` | `local` (runs directory on this machine) or `ssh` |
| `servers[].connection.target` | ssh host from `~/.ssh/config` |
| `servers[].runs` | runs directory on that server |
| `servers[].capture.interface` | interface for `server start` |
| `servers[].capture.networks` | Docker network names or globs, one sensor each |
| `servers[].capture.rotate` | rotation interval (default `5m`) |
| `servers[].capture.sample` | `{ every: 1h, for: 5m }`: pcaps only in windows |
| `servers[].capture.native` | tcpdump only, no Docker |
| `servers[].capture.oracle` | record the oracle alongside |
| `servers[].processing` | another ssh server that processes this one's pcaps |
| `servers[].workers` | pcaps processed at once there (default all cores) |
| `servers[].hosts` | address → name; also the expected hosts of a site run's `integrity` |
| `classify` | rules, first match wins: `{ scope: internal\|external, sni: <glob>, class: <name> }` |
| `priority` | classes, most important first |

Default rules, in order:

| Match | Class |
|---|---|
| `scope: internal` (private, loopback, link-local, or a named host) | `dependency` |
| `sni: *.ubuntu.com` | `os-updates` |
| `sni: registry-1.docker.io`, `*.docker.io`, `*.docker.com`, `pypi.org` | `registry` |
| `sni: github.com` | `code-hosting` |
| `scope: external` | `unknown-external` |
| nothing | `unclassified` |

Default priority: `new`, `dependency`, `unknown-external`, `registry`,
`code-hosting`, `os-updates`. `new` is not a rule: a connection first seen in
the last 24 h, once the server has older data.

```yaml
servers:
  - name: <server>
    connection: { type: ssh, target: <ssh-host> }
    runs: /var/lib/tlsinv/runs
    capture: { interface: br0, rotate: 5m, sample: { every: 1h, for: 5m } }
classify:
  - { scope: internal, class: dependency }
  - { sni: "*.ubuntu.com", class: os-updates }
  - { scope: external, class: unknown-external }
priority: [new, dependency, unknown-external, os-updates]
```

## Licence

- Code: Apache-2.0 ([LICENSE](LICENSE), [NOTICE](NOTICE)), chosen for its
  explicit patent grant next to a patent-pending fingerprint suite.
- tlsinv consumes the output of FoxIO's Zeek plugin and does not implement
  JA4+ itself.
- JA4 (TLS client): BSD 3-Clause, no patent claims.
- JA4+ (JA4S, JA4H, JA4L, JA4X, …): patent-pending, FoxIO License 1.1:
  permissive for academic and internal business use, not for monetization.
  Selling JA4+ as part of a product needs an OEM licence from FoxIO. This
  project is not monetized.
