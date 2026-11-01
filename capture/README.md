# Capture

`tlsinv capture start <interface>` runs tcpdump in a container and records
every TCP/443 packet, full frames, into hourly pcaps of a new site run.

| Mode | Interface | Sees |
|---|---|---|
| host | the machine's own NIC | that machine's traffic |
| bridge | a hypervisor bridge or mirror port | every host crossing it |

JA4 comes from the ClientHello, so both modes give the same fingerprint.

Why pcaps and not Zeek logs: every fingerprint can be recomputed from the
packets by another implementation (`tlsinv verify`), and a Zeek or plugin bug
costs a reprocessing run, not the recording.

Failure behaviour:

- A crash: Docker restarts the sensor, which opens a new file. The gap stays
  visible in the file names.
- `tlsinv capture stop` sends SIGTERM, so the last pcap is complete. A SIGKILL
  leaves a partial last packet, which `tlsinv process` handles and reports.
