#!/usr/bin/env bash
# Run Zeek offline over a pcap and emit ssl.log as JSON lines on stdout.
#   ingest/pcap_to_json.sh data/go-24.pcap > data/go-24.ssl.json
#
# Offline over stored captures rather than live on every host: one Zeek instance
# serves any number of capture points, and the pcaps stay as evidence.
set -euo pipefail

pcap="$(cd "$(dirname "${1:?usage: pcap_to_json.sh <file.pcap>}")" && pwd)/$(basename "$1")"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# -C: virtual NICs offload checksum computation, so Zeek would drop every packet
# as corrupt and silently produce no ssl.log at all.
docker run --rm -v "$pcap:/in.pcap:ro" -v "$work:/out" -w /out tlsinv-sensor \
  zeek -C -r /in.pcap local LogAscii::use_json=T >/dev/null 2>&1 || true

[ -s "$work/ssl.log" ] && cat "$work/ssl.log"
