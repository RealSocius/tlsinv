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

## Two profiles

| Profile | What it is |
|---|---|
| `lab` | A reference environment that provisions its own hosts, drives its own traffic and knows its own ground truth completely. Start here. It reaches public HTTPS endpoints to produce handshakes, so it needs outbound network. |
| `site` | Pointed at an existing network and an existing source of truth. |

## Two capture modes

| Mode | Where the sensor runs | When |
|---|---|---|
| `host` | On the observed machine | No bridge or SPAN access, or a switched segment that will not show you other hosts' traffic |
| `bridge` | On a bridge carrying the traffic of many hosts | A hypervisor bridge, a mirror port |

The fingerprint is identical either way: JA4 is derived from the ClientHello and
does not depend on where you stand.

## Quickstart

```sh
docker build -t tlsinv-sensor sensor/
TLSINV_IFACE=eth0 sensor/run.sh            # prints runs/<UTC start>-site
# produce some traffic, then:
ingest/process.sh runs/<run>                # pcaps -> derived/ssl.parquet
evaluate/verify_ja4.sh runs/<run>           # recompute every JA4 independently
evaluate/integrity.sh runs/<run> <host ip>  # did every expected host yield JA4?
```

## Runs

Every capture is a run: `runs/<UTC start>-<profile>/` with `meta.json` (code
commit, versions, configuration), the raw captures under `raw/`, and
`SHA256SUMS` over both. A run is never overwritten; `raw/` is made read-only as
soon as a file is complete. Everything under `derived/` is rebuilt from `raw/`
on demand.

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
