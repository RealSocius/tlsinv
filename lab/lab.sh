#!/usr/bin/env bash
# Drive the reference lab.
#
#   lab/lab.sh provision        install each machine's stack, copy scripts over
#   lab/lab.sh start            start pcap and the oracle on every machine
#   lab/lab.sh workload         exercise every stack's TLS client
#   lab/lab.sh stop             stop both and collect into ./data
#
# Machines are created out of band (orb create); this script never creates or
# deletes them.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(dirname "$here")"
out="${TLSINV_DATA:-$root/data}"
remote=/opt/tlsinv

names()   { sed -n 's/.*- { name: \([^,]*\),.*/\1/p' "$here/machines.yaml"; }
stack_of(){ sed -n "s/.*- { name: $1, .*stack: \([a-z]*\),.*/\1/p" "$here/machines.yaml"; }
pkgs_of() { sed -n "s/.*- { name: $1, .*packages: \[\(.*\)\] }.*/\1/p" "$here/machines.yaml" | tr -d ','; }

on()   { orb -m "$1" sudo sh -c "$2"; }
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
  for m in $(names); do
    on "$m" "rm -f $remote/capture.pcap $remote/oracle.json
             # Full frames: JA4 is computed from the ClientHello, a short snaplen
             # would truncate it.
             setsid tcpdump -i eth0 -s 0 -w $remote/capture.pcap 'tcp port 443' >/dev/null 2>&1 < /dev/null &
             setsid sh -c \"bpftrace $remote/connect.bt 2>/dev/null | grep --line-buffered '^{' > $remote/oracle.json\" >/dev/null 2>&1 < /dev/null &
             sleep 1"
    echo "$m started"
  done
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
  mkdir -p "$out"
  for m in $(names); do
    # -x, not -f: a -f pattern would also match this shell's own command line
    # and the shell would kill itself before collecting anything.
    on "$m" "pkill -x tcpdump >/dev/null 2>&1; pkill -x bpftrace >/dev/null 2>&1; sleep 1; true"
    orb -m "$m" sudo cat "$remote/capture.pcap" > "$out/$m.pcap" 2>/dev/null || true
    orb -m "$m" sudo cat "$remote/oracle.json" > "$out/$m.oracle.json" 2>/dev/null || true
    printf '%-9s %8s bytes pcap  %4s oracle records\n' "$m" \
      "$(wc -c < "$out/$m.pcap" 2>/dev/null || echo 0)" \
      "$(grep -c . "$out/$m.oracle.json" 2>/dev/null || echo 0)"
  done
  ;;

*) echo "unknown subcommand: $1" >&2; exit 2 ;;
esac
