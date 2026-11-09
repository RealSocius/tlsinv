# Runs

Every recording is one directory, named after its start in UTC:

```
runs/20261015T223818Z-lab/
  meta.json      who, when, which code: tlsinv commit and dirty flag,
                 versions, interface, hosts
  raw/           the recording: zeek/ records and the policy that wrote
                 them, pcap/ pcaps, oracle output
  SHA256SUMS     over meta.json and raw/
  derived/       everything computed; delete it and rebuild with tlsinv process
  live/          the sensors' live Zeek logs: for watching, never sealed
  RECORDING      present while sensors still write; the newest pcap of each
                 sensor is then skipped by processing and sealing
```

- A run is never overwritten. A new recording always gets a new directory.
- `meta.json` and `raw/` are read-only once sealed. A site run seals each pcap
  when the sensor has moved on to the next one, and each record once it is
  compressed.
- `tlsinv run open <profile> <meta.json>` opens a run that several sensors
  record into (`tlsinv capture start <if> --into <run> --as <name>`), and
  `tlsinv run seal <run>` closes it. A lab with twelve machines is one run.
- The binary refuses to record without a VCS stamp, so every run names the
  exact code that produced it.
