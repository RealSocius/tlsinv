# reference_pcap.sh runs the FoxIO JA4 reference over one pcap, see docker.EachPcap.
#
# Arguments:
#   $1: the pcap, relative to /run.
#   $2: its derived name.
#
# Outputs in /work:
#   <derived name>.json: the JA4 of every stream.
#   <derived name>.err, <derived name>.exit: the messages and exit code.
#
# No single quote in this file: it runs inside sh -c with single quotes.

python3 /ja4/ja4.py "/run/$1" -J --ja4 > "/work/$2.json" 2> "/work/$2.err"; echo $? > "/work/$2.exit"
