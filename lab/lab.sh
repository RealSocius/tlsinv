#!/usr/bin/env bash
# Drive the reference lab.
#
#   lab/lab.sh provision        install each machine's stack, copy scripts over
#   lab/lab.sh start            open a run, start pcap and the oracle everywhere
#   lab/lab.sh workload         exercise every stack's TLS client
#   lab/lab.sh stop             stop both, collect into the run, seal it
#
# Machines are created out of band (orb create); this script never creates or
# deletes them.
#
# Every run lands in its own runs/<UTC start>-lab directory and is sealed with
# checksums on stop. Nothing here ever overwrites or deletes an earlier run.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(dirname "$here")"
runs="${TLSINV_RUNS:-$root/runs}"
current="$runs/.current-lab"
remote=/opt/tlsinv

names()   { sed -n 's/.*- { name: \([^,]*\),.*/\1/p' "$here/machines.yaml"; }
stack_of(){ sed -n "s/.*- { name: $1, .*stack: \([a-z]*\),.*/\1/p" "$here/machines.yaml"; }
pkgs_of() { sed -n "s/.*- { name: $1, .*packages: \[\(.*\)\] }.*/\1/p" "$here/machines.yaml" | tr -d ','; }

on()   { orb -m "$1" sudo sh -c "$2"; }
run_dir() { [ -f "$current" ] || { echo "no open run, call start first" >&2; exit 1; }; cat "$current"; }
# Scripts are copied, never interpolated into a command line: the workloads
# contain heredocs and both kinds of quote.
push() { orb -m "$1" sudo tee "$remote/$(basename "$2")" < "$2" >/dev/null; }

case "${1:?see header for usage}" in

provision)
  for m in $(names); do
    s="$(stack_of "$m")"
    printf '%-9s %-8s ' "$m" "$s"
    on "$m" "mkdir -p $remote"
    on "$m" "DEBIAN_FRONTEND=noninteractive apt-get update -qq >/dev/null 2>&1 &&
             DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends \
               tcpdump bpftrace ca-certificates $(pkgs_of "$m") >/dev/null 2>&1" \
      && echo -n "installed " || { echo "FAILED"; continue; }
    push "$m" "$root/truth/connect.bt"
    push "$m" "$here/workload/$s.sh"
    echo "ok"
  done
  ;;

start)
  [ -f "$current" ] && { echo "run $(cat "$current") is still open, stop it first" >&2; exit 1; }
  id="$(date -u +%Y%m%dT%H%M%SZ)"
  dir="$runs/$id-lab"
  mkdir -p "$dir/raw"
  "$root/lab/meta.sh" "$id" > "$dir/meta.json"
  for m in $(names); do
    on "$m" "mkdir -p $remote/runs/$id
             # Full frames: JA4 is computed from the ClientHello, a short snaplen
             # would truncate it.
             setsid tcpdump -i eth0 -s 0 -w $remote/runs/$id/capture.pcap 'tcp port 443' >/dev/null 2>&1 < /dev/null &
             setsid sh -c \"bpftrace $remote/connect.bt 2>/dev/null | grep --line-buffered '^{' > $remote/runs/$id/oracle.json\" >/dev/null 2>&1 < /dev/null &
             sleep 1"
    echo "$m started"
  done
  echo "$dir" > "$current"
  echo "run $dir"
  ;;

workload)
  for m in $(names); do
    printf '%-9s ' "$m"
    on "$m" "sh $remote/$(stack_of "$m").sh" >/dev/null 2>&1 || true
    on "$m" "DEBIAN_FRONTEND=noninteractive apt-get update -qq >/dev/null 2>&1" || true
    echo done
  done
  ;;

stop)
  dir="$(run_dir)"
  id="$(basename "$dir" -lab)"
  for m in $(names); do
    # -x, not -f: a -f pattern would also match this shell's own command line
    # and the shell would kill itself before collecting anything.
    on "$m" "pkill -x tcpdump >/dev/null 2>&1; pkill -x bpftrace >/dev/null 2>&1; sleep 1; true"
    orb -m "$m" sudo cat "$remote/runs/$id/capture.pcap" > "$dir/raw/$m.pcap"
    orb -m "$m" sudo cat "$remote/runs/$id/oracle.json" > "$dir/raw/$m.oracle.json"
    printf '%-9s %8s bytes pcap  %4s oracle records\n' "$m" \
      "$(wc -c < "$dir/raw/$m.pcap")" "$(grep -c . "$dir/raw/$m.oracle.json" || true)"
  done
  jq --arg t "$(date -u +%Y-%m-%dT%H:%M:%SZ)" '.stopped = $t' "$dir/meta.json" > "$dir/meta.json.tmp"
  mv "$dir/meta.json.tmp" "$dir/meta.json"
  (cd "$dir" && shasum -a 256 meta.json raw/* > SHA256SUMS)
  chmod a-w "$dir/meta.json" "$dir/SHA256SUMS" "$dir"/raw/*
  rm "$current"
  echo "sealed $dir"
  ;;

*) echo "unknown subcommand: $1" >&2; exit 2 ;;
esac
