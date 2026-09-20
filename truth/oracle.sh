#!/usr/bin/env bash
# Record which process opened which connection, as JSON lines.
#   truth/oracle.sh > logs/oracle.json          # until interrupted
#   TLSINV_SECONDS=300 truth/oracle.sh > out     # bounded run
#
# This is a measurement instrument, not part of the artifact: it needs
# privileges a passive sensor does not have, and it only runs during collection
# windows.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
secs="${TLSINV_SECONDS:-0}"

run() { if [ "$secs" -gt 0 ]; then timeout "$secs" bpftrace "$here/connect.bt"; else bpftrace "$here/connect.bt"; fi; }

# bpftrace writes warnings to stdout, interleaved with the records.
run | grep --line-buffered '^{'
