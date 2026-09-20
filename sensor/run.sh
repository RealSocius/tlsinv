#!/usr/bin/env bash
# Start the sensor. Reads TLSINV_IFACE (default eth0) and TLSINV_LOGS
# (default ./logs).
set -euo pipefail

iface="${TLSINV_IFACE:-eth0}"
logs="$(cd "${TLSINV_LOGS:-./logs}" 2>/dev/null && pwd || { mkdir -p "${TLSINV_LOGS:-./logs}"; cd "${TLSINV_LOGS:-./logs}"; pwd; })"

# -C disables checksum validation. Virtual NICs offload checksum computation, so
# Zeek sees them as invalid and drops the packets before any analyser runs. The
# failure is silent: conn.log keeps growing while ssl.log is never created.
# Disabling offloading per NIC instead would mean touching hosts we only observe.
#
# LogAscii::use_json=T makes the logs self-describing. Zeek's TSV needs a
# hand-maintained column schema that would have to track every plugin change.
exec docker run --rm --name tlsinv-sensor \
  --network host --cap-add NET_RAW --cap-add NET_ADMIN \
  -v "$logs:/logs" -w /logs \
  tlsinv-sensor \
  zeek -C -i "$iface" local LogAscii::use_json=T
