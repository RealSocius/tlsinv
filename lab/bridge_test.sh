#!/usr/bin/env bash
# Test the field setup before the field: bridge capture and crash recovery.
#   lab/bridge_test.sh [machine]          default machine: lab-a
#
# Inside one lab machine, two network namespaces hang off a Linux bridge, the
# way VMs hang off br0 on a hypervisor. The sensor runs exactly as in the field
# (sensor/run.sh) on that bridge. Namespace a is also captured from the inside
# (host mode) as the reference. Halfway through, the sensor is killed with
# SIGKILL to stand in for a crash.
#
# Passes if every handshake namespace a made is in the bridge capture with the
# same JA4, namespace b is seen too, Docker restarted the sensor, and the
# restart opened a new file instead of overwriting one.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
m="${1:-lab-a}"
on() { orb -m "$m" sudo sh -c "$1"; }

traffic() {
  for ns in a b; do
    on "for u in https://example.com https://www.debian.org https://github.com; do
          ip netns exec tlsinv-$ns curl -s -o /dev/null --max-time 10 \$u || true; done"
  done
}

on "docker rm -f tlsinv-sensor >/dev/null 2>&1 || true
    ip netns del tlsinv-a 2>/dev/null || true; ip netns del tlsinv-b 2>/dev/null || true
    ip link del tlsinv-br 2>/dev/null || true
    ip link add tlsinv-br type bridge && ip addr add 10.77.0.1/24 dev tlsinv-br && ip link set tlsinv-br up
    for i in a:2 b:3; do ns=\${i%:*}; n=\${i#*:}
      ip netns add tlsinv-\$ns
      ip link add veth-\$ns type veth peer name eth0 netns tlsinv-\$ns
      ip link set veth-\$ns master tlsinv-br up
      ip -n tlsinv-\$ns addr add 10.77.0.\$n/24 dev eth0
      ip -n tlsinv-\$ns link set eth0 up; ip -n tlsinv-\$ns link set lo up
      ip -n tlsinv-\$ns route add default via 10.77.0.1
    done
    sysctl -qw net.ipv4.ip_forward=1
    iptables -t nat -C POSTROUTING -s 10.77.0.0/24 -j MASQUERADE 2>/dev/null \
      || iptables -t nat -A POSTROUTING -s 10.77.0.0/24 -j MASQUERADE"

dir="$(on "cd '$root' && TLSINV_IFACE=tlsinv-br sensor/run.sh" | sed -n 's/^run //p')"
on "setsid ip netns exec tlsinv-a tcpdump -i eth0 -s 0 -w '$dir/raw/hostmode-a.pcap' 'tcp port 443' >/dev/null 2>&1 < /dev/null &"
sleep 3
traffic

before="$(on "ls '$dir/raw/pcap'")"
on "kill -9 \$(docker container inspect -f '{{.State.Pid}}' tlsinv-sensor)"
for _ in $(seq 30); do
  [ "$(on "docker container inspect -f '{{.RestartCount}} {{.State.Running}}' tlsinv-sensor")" = "1 true" ] && break
  sleep 1
done
restarts="$(on "docker container inspect -f '{{.RestartCount}}' tlsinv-sensor")"
sleep 3
traffic

on "docker stop tlsinv-sensor >/dev/null; docker rm tlsinv-sensor >/dev/null
    pkill -x tcpdump || true
    ip netns del tlsinv-a; ip netns del tlsinv-b; ip link del tlsinv-br
    iptables -t nat -D POSTROUTING -s 10.77.0.0/24 -j MASQUERADE"
after="$(ls "$dir/raw/pcap")"

"$root/ingest/process.sh" "$dir" >/dev/null
"$root/evaluate/verify_ja4.sh" "$dir" >/dev/null 2>&1 || { echo "FAIL JA4 verification" >&2; exit 1; }

cd "$dir"
duckdb <<'SQL'
CREATE TEMP TABLE s AS SELECT filename = 'hostmode-a' AS hostmode, "id.orig_h" AS src, "id.orig_p" AS sport,
  "id.resp_h" AS dst, "id.resp_p" AS dport, ja4 FROM 'derived/ssl.parquet';
CREATE TEMP TABLE compared AS
  SELECT h.src, h.sport, h.ja4 AS host_ja4, b.ja4 AS bridge_ja4
  FROM (SELECT * FROM s WHERE hostmode) h
  LEFT JOIN (SELECT * FROM s WHERE NOT hostmode) b USING (src, sport, dst, dport);
COPY compared TO 'derived/bridge_vs_host.parquet' (FORMAT parquet);
SELECT count(*) AS hostmode_handshakes,
       count(bridge_ja4) AS seen_on_bridge,
       count(*) FILTER (WHERE host_ja4 = bridge_ja4) AS same_ja4,
       (SELECT count(*) FROM s WHERE NOT hostmode AND src = '10.77.0.3') AS b_on_bridge
FROM compared;
SQL

result="$(duckdb -noheader -list -c "SELECT count(*) = count(*) FILTER (WHERE host_ja4 = bridge_ja4) AND count(*) > 0 FROM 'derived/bridge_vs_host.parquet'")"
b="$(duckdb -noheader -list -c "SELECT count(*) FROM 'derived/ssl.parquet' WHERE filename <> 'hostmode-a' AND \"id.orig_h\" = '10.77.0.3'")"
printf 'restarts %s\npcaps before kill: %s\npcaps after: %s\n' "$restarts" "$(echo $before)" "$(echo $after)"
[ "$result" = true ] && [ "$b" -gt 0 ] && [ "$restarts" = 1 ] \
  && [ "$(echo "$after" | wc -l)" -gt "$(echo "$before" | wc -l)" ] \
  && echo "PASS $dir" || { echo "FAIL $dir" >&2; exit 1; }
