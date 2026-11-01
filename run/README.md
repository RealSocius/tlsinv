# Runs

Every recording is one directory, named after its start in UTC:

```
runs/20261015T223818Z-lab/
  meta.json      who, when, which code: tlsinv commit and dirty flag,
                 versions, interface, hosts
  raw/           the recording: pcaps, oracle output
  SHA256SUMS     over meta.json and raw/
  derived/       everything computed; delete it and rebuild with tlsinv process
```

- A run is never overwritten. A new recording always gets a new directory.
- `meta.json` and `raw/` are read-only once sealed. A site run seals each pcap
  when the sensor has moved on to the next one.
- `tlsinv import <profile> <meta.json> <file>...` seals a recording made
  elsewhere, for example by a lab that captures on its own machines.
- The binary refuses to record without a VCS stamp, so every run names the
  exact code that produced it.
