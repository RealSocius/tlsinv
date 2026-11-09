# Evaluate

Each check is a query in this directory, run by DuckDB inside the run.

| Command | Query | Answers |
|---|---|---|
| `tlsinv label <run>` | `label.sql` | which process made each handshake; coverage; what stayed unlabelled and why |
| `tlsinv verify <run>` | `verify.sql` | does a second, independent JA4 implementation agree |
| | `coverage.sql` | with records: are the handshakes in the pcaps also in the records, with the same JA4, and the other way round |
| `tlsinv integrity <run> [ip...]` | `integrity.sql` | checksums intact, JA4 from every expected host every day, no gap over an hour |

`verify` recomputes each JA4 with FoxIO's Python reference on top of tshark,
which shares no code with the Zeek plugin. One disagreement is known and
reported under its own verdict: when a ClientHello carries both
`signature_algorithms` (0x000d) and `signature_algorithms_cert` (0x0032), the
reference may hash the latter. The JA4 spec hashes only 0x000d, which is what
Zeek does.

`coverage.sql` measures loss rather than failing on it: a handshake missing
from the records is live capture loss, one missing from a pcap is loss on the
pcap side. It fails only when one handshake has two different JA4s.

`verify` and `integrity` exit non-zero when a run should not be used.
