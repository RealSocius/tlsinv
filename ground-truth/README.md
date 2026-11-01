# Ground truth

Labels say what a handshake really was. Their source sets what a run can be
used for:

| Quality | Source | Usable for |
|---|---|---|
| A | the oracle | training, calibration, evaluation |
| B | declared infrastructure (inventory, version history) | asset-level evaluation |
| C | none | inference with a shipped model |

`tlsinv oracle` attaches `connect.bt` to the kernel tracepoint
`sock:inet_sock_set_state` and prints one JSON line per TCP connection: four
tuple, pid, process name. It needs root and eBPF, which a passive sensor never
has, so it runs only where labels are collected.

Both address families are traced: the JDK reaches IPv4 servers through
`AF_INET6` sockets, and an IPv4-only filter misses every Java connection.

Adapters for declared infrastructure (quality B) are planned.
