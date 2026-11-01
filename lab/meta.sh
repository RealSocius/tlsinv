#!/usr/bin/env bash
# Describe the lab as it is right now, as JSON on stdout.
#   lab/meta.sh <run id>
#
# A JA4 value is a function of the library version that produced it. Without
# the versions recorded at capture time, a fingerprint change between two runs
# cannot be told apart from a change in the lab.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(dirname "$here")"
id="${1:?usage: meta.sh <run id>}"

names()   { sed -n 's/.*- { name: \([^,]*\),.*/\1/p' "$here/machines.yaml"; }
pkgs_of() { sed -n "s/.*- { name: $1, .*packages: \[\(.*\)\] }.*/\1/p" "$here/machines.yaml" | tr -d ','; }

machine() {
  local m="$1"
  # libssl3t64 is the 24.04+ name after the time_t transition. dpkg-query
  # reports whichever of the two is absent with an empty version.
  orb -m "$m" sh -c "
    . /etc/os-release
    printf '%s\n%s\n%s\n' \"\$VERSION_ID\" \"\$(uname -r)\" \"\$(hostname -I | cut -d' ' -f1)\"
    dpkg-query -W -f='\${Package}=\${Version}\n' $(pkgs_of "$m") libssl3 libssl3t64 ca-certificates tcpdump bpftrace 2>/dev/null || true
  " | jq -R -s --arg name "$m" '
    split("\n") | map(select(length > 0)) |
    { name: $name, release: .[0], kernel: .[1], ip: .[2],
      packages: (.[3:] | map(split("=") | select(.[1] != "") | { (.[0]): .[1] }) | add) }'
}

jq -n \
  --arg id "$id" \
  --arg started "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  --arg commit "$(git -C "$root" rev-parse HEAD)" \
  --arg dirty "$(git -C "$root" status --porcelain --untracked-files=no)" \
  --arg orb "$(orb version | head -1)" \
  --slurpfile machines <(for m in $(names); do machine "$m"; done) \
  '{ id: $id, profile: "lab", started: $started,
     tlsinv: { commit: $commit, dirty: ($dirty != "") },
     orbstack: $orb, machines: $machines }'
