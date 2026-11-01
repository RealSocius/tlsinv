#!/usr/bin/env bash
# Start the sensor as a long-running capture.
#   TLSINV_IFACE=br0 sensor/run.sh
#
# Reads TLSINV_IFACE (default eth0) and TLSINV_RUNS (default ./runs). Opens a new
# runs/<UTC start>-site directory and records hourly pcaps into it; Zeek runs
# over them afterwards (ingest/process.sh). The pcaps are the evidence: every
# JA4 value can be recomputed from them by another implementation.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
iface="${TLSINV_IFACE:-eth0}"
runs="${TLSINV_RUNS:-$root/runs}"

docker container inspect tlsinv-sensor >/dev/null 2>&1 && { echo "a tlsinv-sensor container exists already" >&2; exit 1; }

id="$(date -u +%Y%m%dT%H%M%SZ)"
dir="$(mkdir -p "$runs/$id-site/raw/pcap" && cd "$runs/$id-site" && pwd)"

jq -n \
  --arg id "$id" --arg iface "$iface" \
  --arg started "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  --arg commit "$(git -C "$root" rev-parse HEAD)" \
  --arg dirty "$(git -C "$root" status --porcelain --untracked-files=no)" \
  --arg image "$(docker image inspect tlsinv-sensor --format '{{.Id}}')" \
  --arg host "$(uname -n)" --arg kernel "$(uname -r)" \
  '{ id: $id, profile: "site", started: $started, interface: $iface,
     tlsinv: { commit: $commit, dirty: ($dirty != "") },
     sensor_image: $image, host: $host, kernel: $kernel }' > "$dir/meta.json"
(cd "$dir" && shasum -a 256 meta.json > SHA256SUMS)
chmod a-w "$dir/meta.json" "$dir/SHA256SUMS"

# -s 0: full frames, a short snaplen would truncate the ClientHello.
# -G 3600 with a timestamped name: a new file every hour and after every
# restart, so a restart can never overwrite what was recorded before it.
# -Z root: tcpdump otherwise drops to its own user and cannot write the mount.
# --restart: a crash costs the gap until Docker restarts it, not the rest of
# the observation window; the gap stays visible in the file timestamps.
docker run -d --name tlsinv-sensor --restart unless-stopped \
  --network host --cap-add NET_RAW --cap-add NET_ADMIN -e TZ=UTC \
  -v "$dir/raw/pcap:/pcap" \
  tlsinv-sensor \
  tcpdump -i "$iface" -s 0 -Z root -G 3600 -w '/pcap/%Y%m%dT%H%M%SZ.pcap' 'tcp port 443' >/dev/null

echo "run $dir"
