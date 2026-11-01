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
capture  ──pcaps──▶  ingest  ──ssl.parquet──▶  evaluate  ──▶  resolve (planned)
                                   ▲
ground-truth (optional oracle) ────┘           run: the on-disk format all steps share
```

| Step | Directory | What it does |
|---|---|---|
| Capture | [`capture/`](capture/README.md) | Records hourly pcaps of TLS traffic, on a host or on a bridge |
| Ground truth | [`ground-truth/`](ground-truth/README.md) | Optional oracle: which process opened which connection |
| Ingest | [`ingest/`](ingest/README.md) | Zeek and the JA4 plugin turn pcaps into `derived/ssl.parquet` |
| Evaluate | [`evaluate/`](evaluate/README.md) | Labels, an independent JA4 recomputation, integrity checks |
| Runs | [`run/`](run/README.md) | One sealed directory per recording; never overwritten |
| Resolve | planned | Calibrated mapping from observation to software stack |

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
happen, from every run that is still recording: who talks to whom in the last
minute, and a feed. **Servers** lists where you capture and the
runs of each, with the pipeline steps a run has gone through; `p`, `l`, `v`, `i`
run a step on the selected run, `a` runs all of them. **Inventory** shows what
runs where, as a tree of server → host → service; `enter` opens the
handshakes behind a host or service, with whom it talks, `r` gives a host a
name, `/` filters. `?` explains the rest.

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

All of it goes through [`kit/`](kit), which holds no UI code, so another front
end can sit on the same backend.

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
