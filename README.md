# tlsinv

Passive asset discovery from TLS metadata, with a calibrated confidence per
finding.

A network sensor reads JA4+ fingerprints off observed TLS handshakes. A resolver
maps those observations to software stacks and states, for every mapping, how
likely it is to be right — a number you can check rather than trust. Nothing is
sent, scanned or probed.

Status: early. Capture, ingest, labelling and the integrity checks work; the
resolver does not exist yet.

## Why a confidence value

A TLS fingerprint identifies the library that produced the handshake, not the
application on top of it. Many programs share one library and therefore one
fingerprint. A tool that answers "this host runs X" hides that ambiguity; this
one measures it and reports it as a probability whose calibration is verifiable.

## How it fits together

```
capture  ──records, pcaps──▶  ingest  ──ssl.parquet──▶  evaluate  ──labelled──▶  resolve
                                   ▲
ground-truth (optional oracle) ────┘           run: the on-disk format all steps share
```

| Step | Directory | What it does |
|---|---|---|
| Capture | [`capture/`](capture/README.md) | Zeek records of every TLS handshake plus TCP/443 pcaps, all the time or sampled, on a host or a bridge |
| Ground truth | [`ground-truth/`](ground-truth/README.md) | Optional oracle: which process opened which connection |
| Ingest | [`ingest/`](ingest/README.md) | Records into `derived/ssl.parquet`, Zeek with the JA4 plugin over the pcaps into `derived/pcap_ssl.parquet` |
| Evaluate | [`evaluate/`](evaluate/README.md) | Labels, an independent JA4 recomputation, integrity checks |
| Runs | [`run/`](run/README.md) | One sealed directory per recording; never overwritten |
| Resolve | [`resolve/`](resolve/README.md) | Naive Bayes and comparison models, calibrated and measured on separate parts of a run |

## Install

Needs Go, Docker, DuckDB and, for the oracle only, bpftrace.

```sh
go build -o bin/tlsinv ./cmd/tlsinv          # stamps the commit into the binary
GOOS=linux GOARCH=amd64 go build -o bin/tlsinv-linux-amd64 ./cmd/tlsinv
bin/tlsinv build                             # sensor and verify images
```

## The terminal UI

`tlsinv` without arguments opens it, laid out in panes like lazygit. **Map**
draws who calls whom. **Live** shows handshakes seconds after they
happen, from every run that is still recording, as classes, connections and
detail. **Servers** lists where you capture and the runs of each, with the
pipeline steps a run has gone through; `p`, `l`, `v`, `i` run a step on the
selected run, `a` runs all of them. **Inventory** shows hosts, then a host's
connections (who calls it, then its calls by class), then the detail with the
handshakes behind it; `r` gives a host a name, `/` filters. `?` explains the
rest.

Servers and host names live in `~/.config/tlsinv/config.yaml`. A `local` server
is a runs directory on this machine. Servers reached over `ssh` (deploy, remote
capture, sync) are next; until then they are listed with an explanatory error.

Connections are judged, not just listed: every one gets a class, and classes
have a priority. The defaults, most important first, are new (first seen in the
last 24 h), dependency (host to host inside the network), unknown-external,
registry, code-hosting and os-updates. Both are set in the config:

```yaml
classify:                         # first match wins
  - { scope: internal, class: dependency }
  - { sni: "*.ubuntu.com", class: os-updates }
  - { sni: "registry-1.docker.io", class: registry }
  - { scope: external, class: unknown-external }
priority: [new, dependency, unknown-external, registry, os-updates]
```

`tlsinv graph --format mermaid` (or `dot`) draws who calls whom with the same
classes, for documents.

All of it goes through [`internal/`](internal) (server, store, topology, live,
pipeline), which holds no UI code, so another front end can sit on the same backend.

## On a server

A server reached over ssh is one entry in the config; everything else runs
from the laptop. ssh goes through `~/.ssh/config`, so jump hosts and connection
sharing apply.

```yaml
servers:
  - name: hv-01
    connection: { type: ssh, target: H-hypervisor }
    runs: /var/lib/tlsinv/runs
    capture: { interface: br0, rotate: 5m }
```

```sh
tlsinv server test hv-01     # read-only: sudo, docker, interface, disk, internet
tlsinv server deploy hv-01   # /opt/tlsinv: tlsinv, pinned duckdb; builds the sensor image
tlsinv server start hv-01    # sensor on the interface, a new site run
tlsinv server sync hv-01     # processes there, copies meta.json and derived/ here
tlsinv server stop hv-01
tlsinv server remove hv-01   # sensor, images, binaries; the runs stay
```

Raw data never leaves the server: processing and verification run there, and
the laptop keeps only `meta.json` and `derived/` in `~/.cache/tlsinv/<server>`.

Full pcaps of a busy bridge do not fit on a disk for weeks, so a field sensor
records them in windows and Zeek's records cover the rest:

```yaml
    capture: { interface: br0, rotate: 5m, sample: { every: 1h, for: 5m } }
```

`tlsinv verify` then recomputes the JA4 of every handshake in the windows and
compares the records with the pcaps of the same time.

A capture host that should run nothing but tcpdump (a hypervisor carrying
other machines' network, say) records natively and leaves processing to
another server:

```yaml
  - name: hv-01
    connection: { type: ssh, target: H-hypervisor }
    runs: /var/lib/tlsinv/runs
    capture: { interface: br0, rotate: 5m, native: true }
    processing: tools-1           # another server with Docker
```

There tcpdump runs as a transient systemd unit, restarted after a crash and
gone when stopped; nothing is installed besides the tlsinv binary. On sync the
capture host seals its completed pcaps, the laptop streams whatever the
processing server lacks without storing it, and the processing server checks
every copy against the capture host's checksums before processing. Such a host
has no live view; its data lags by the rotation interval.
The TUI does the same with `t`, `D`, `s`, `x`, `y` on the Servers tab, and its
Live tab reads the server's live log over the same connection.

## Quickstart

```sh
tlsinv capture start eth0      # prints runs/<UTC start>-site
# ... traffic flows ...
tlsinv capture stop
tlsinv process <run>           # a unique id prefix is enough
tlsinv verify <run>
tlsinv integrity <run> 10.0.0.5    # expected hosts
tlsinv runs
```

## Licensing of JA4+

This project consumes the output of FoxIO's Zeek plugin; it does not implement
JA4+ itself.

- **JA4** (TLS client fingerprinting) is BSD 3-Clause, with no patent claims.
- **JA4+** (JA4S, JA4H, JA4L, JA4X and the rest) is patent-pending and licensed
  under the FoxIO License 1.1, which is permissive for academic and internal
  business use but not for monetization.

Anyone selling JA4+ as part of a product needs an OEM licence from FoxIO. This
project is not monetized.

The code in this repository is Apache-2.0, chosen over MIT for its explicit
patent grant — a deliberate choice next to a patent-pending fingerprint suite.
