# attribution

Records which process opened which TCP connection: the labels `label` joins
to handshakes. Flags: [root README](../../README.md#commands).

| Quality | Source | Usable for |
|---|---|---|
| A | the oracle | training, calibration, evaluation |
| B | declared infrastructure (inventory, version history) | asset-level evaluation; no adapter exists yet |
| C | none | inference with a shipped model |

| Input | Output |
|---|---|
| kernel tracepoint `sock:inet_sock_set_state` via [`connect.bt`](connect.bt) | `tlsinv oracle`: JSON lines on stdout |
| `capture start --oracle` | `raw/<hostname>.oracle.json`, stderr in `live/oracle.err` |

Fields per line: `ts` (Unix epoch, UTC), `family`, `saddr`, `saddr6`,
`sport`, `daddr`, `daddr6`, `dport`, `pid`, `comm`.

- SYN_SENT gives pid and comm, ESTABLISHED the source port; the socket
  pointer links the two.
- IPv4 and IPv6 are traced: the JDK reaches IPv4 servers through `AF_INET6`
  sockets, so an IPv4-only filter misses every Java connection.
- Tracepoints are stable kernel ABI; a kprobe on `tcp_v4_connect` is not.

## Failure behaviour

- Needs root, eBPF and bpftrace, which a passive sensor never has; so it
  runs only where labels are collected, never as part of capture by default.
- bpftrace missing or not permitted: error, non-zero exit.
- Non-JSON lines (bpftrace warnings) are dropped.
- Under `--oracle`, systemd restarts it on exit; it stops with `capture stop`.
