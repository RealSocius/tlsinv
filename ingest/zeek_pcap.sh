# zeek_pcap.sh runs Zeek with the JA4 plugin over one pcap, see docker.EachPcap.
#
# Arguments:
#   $1: the pcap, relative to /run.
#   $2: its derived name, the work directory below /work.
#
# Outputs in /work/<derived name>:
#   tcpdump.err: the truncation of a partial last packet, if any.
#   zeek.err, exit: the messages and exit code of Zeek.
#   ssl.log, conn.log, ...: the Zeek logs as JSON.
#
# No single quote in this file: it runs inside sh -c with single quotes.

enter_work_directory() {
	work="/work/$1"; mkdir -p "$work" && cd "$work"
}

# A sensor that died mid-write leaves a partial last packet, at which Zeek
# would stop with exit 1 and drop every open connection; tcpdump -r copies
# every complete packet and leaves the raw file untouched.
copy_complete_packets() {
	tcpdump -r "/run/$1" -w clean.pcap 2>tcpdump.err
}

# zeek -C: virtual NICs offload checksums, so Zeek would drop every packet as
# corrupt and silently produce no ssl.log at all.
run_zeek() {
	zeek -C -r clean.pcap local LogAscii::use_json=T >/dev/null 2>zeek.err; echo $? > exit
}

enter_work_directory "$2"
copy_complete_packets "$1"
run_zeek
rm -f clean.pcap
