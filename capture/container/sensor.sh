# sensor.sh is process 1 of the sensor container.
#
# Environment:
#   INTERFACE, PCAPS, LIVE, RECORDS, POLICY: interface and paths.
#   ROTATE: seconds per pcap and log.
#   STREAMS: Zeek logs kept as records.
#   SAMPLE_EVERY, SAMPLE_FOR, SAMPLE_FILES: pcap windows; unset records all.
#
# Outputs:
#   $PCAPS/<time>.pcap: one per rotation and restart.
#   $RECORDS/*.log.gz: the kept Zeek logs, each complete.
set -u

# compress gzips the kept streams via a temporary name, so every .log.gz is
# complete; the other streams are Zeek's to delete, and may vanish mid-gzip.
compress() {
	set --
	for stream in $STREAMS; do
		set -- "$@" "$RECORDS/$stream".*.log
	done

	for log in "$@"; do
		[ -e "$log" ] && gzip -n -c "$log" > "$log.gz.tmp" && mv "$log.gz.tmp" "$log.gz" && rm "$log"
	done
}

# collect saves open logs: Zeek neither rotates them on stop nor keeps them
# after a crash.
collect() {
	for stream in $STREAMS; do
		log=$LIVE/$stream.log
		[ -s "$log" ] && mv "$log" "$RECORDS/$stream.$(date -u -r "$log" +%Y%m%dT%H%M%SZ)-unrotated.log"
	done
	compress
}

# Flags:
#   -s 0: full frames; a short snaplen truncates the ClientHello.
#   -G, timestamped name: a new file per interval and restart, none overwritten.
#   -Z root: otherwise tcpdump cannot write the mount.
tcpdump_flags=(-i "$INTERFACE" -s 0 -Z root -G "$ROTATE" -w "$PCAPS/%Y%m%dT%H%M%SZ.pcap" 'tcp port 443')

# record_sampled draws a new offset per interval, so windows cannot lock onto
# hourly jobs.
#
# A window ends at the first of:
#   -W: the window's files are written.
#   timeout: the window's end, for a window joined midway.
record_sampled() {
	while :; do
		now=$(date +%s)
		period=$((now - now % SAMPLE_EVERY))
		start=$((period + $(shuf -i 0-$((SAMPLE_EVERY - SAMPLE_FOR)) -n 1)))
		end=$((start + SAMPLE_FOR))

		[ "$now" -lt "$start" ] && sleep "$((start - now))" && now=$(date +%s)
		[ "$now" -lt "$end" ] && timeout "$((end - now))" tcpdump -W "$SAMPLE_FILES" "${tcpdump_flags[@]}"
		sleep "$((period + SAMPLE_EVERY - $(date +%s)))"
	done
}

collect

# On SIGTERM tcpdump flushes its last pcap before the logs are saved.
trap 'trap "" TERM; kill -TERM 0; wait; collect; exit 0' TERM

while :; do sleep 10; compress; done &

# zeek -C: virtual NICs offload checksums; Zeek would drop every packet.
cd "$LIVE" && zeek -C -i "$INTERFACE" local "$POLICY" LogAscii::use_json=T >/dev/null 2>&1 &

if [ -n "${SAMPLE_EVERY:-}" ]; then
	record_sampled &
else
	tcpdump "${tcpdump_flags[@]}" &
fi
wait
