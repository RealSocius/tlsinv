#!/usr/bin/env bash
# Run Zeek offline over a pcap and emit ssl.log as JSON lines on stdout.
#   ingest/pcap_to_json.sh runs/<run>/raw/go-24.pcap > go-24.ssl.json
#
# Offline over stored captures rather than live on every host: one Zeek instance
# serves any number of capture points, and the pcaps stay as evidence.
set -euo pipefail

pcap="$(cd "$(dirname "${1:?usage: pcap_to_json.sh <file.pcap>}")" && pwd)/$(basename "$1")"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# A sensor that dies mid-write leaves a partial last packet. Zeek stops there
# with exit 1 and drops every connection still open at that point. tcpdump -r
# copies every complete packet and stops there; the raw file stays untouched
# and the truncation is reported.
#
# -C: virtual NICs offload checksum computation, so Zeek would drop every packet
# as corrupt and silently produce no ssl.log at all.
docker run --rm -v "$pcap:/in.pcap:ro" -v "$work:/out" -w /out tlsinv-sensor sh -c '
  tcpdump -r /in.pcap -w /out/clean.pcap 2>/out/tcpdump.err
  grep -h "truncated" /out/tcpdump.err
  zeek -C -r /out/clean.pcap local LogAscii::use_json=T' >"$work/zeek.out" 2>&1 \
  || { cat "$work/zeek.out" >&2; exit 1; }
grep -h truncated "$work/zeek.out" | sed "s|^|$1: |" >&2 || true

# Connections without a TLS handshake are legitimate in a single file; the same
# symptom across a whole run is the checksum failure above, which integrity.sh
# catches per host.
if [ -s "$work/ssl.log" ]; then cat "$work/ssl.log"
elif [ -s "$work/conn.log" ]; then echo "$1: connections but no TLS handshake" >&2
fi
