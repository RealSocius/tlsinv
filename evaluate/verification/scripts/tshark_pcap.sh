# tshark_pcap.sh writes the JA4 of the tshark TLS dissector for one pcap, see docker.EachPcap.
#
# Arguments:
#   $1: the pcap, relative to /run.
#   $2: its derived name.
#
# Outputs in /work:
#   <derived name>.csv: the four-tuple and JA4 of every ClientHello.
#   <derived name>.err: the messages.
#
# No single quote in this file: it runs inside sh -c with single quotes.

tshark -r "/run/$1" -Y "tls.handshake.type == 1" -T fields -E header=y -E separator=, -E quote=d \
	-e ip.src -e ipv6.src -e tcp.srcport -e ip.dst -e ipv6.dst -e tcp.dstport -e tls.handshake.ja4 \
	> "/work/$2.csv" 2> "/work/$2.err"; true
