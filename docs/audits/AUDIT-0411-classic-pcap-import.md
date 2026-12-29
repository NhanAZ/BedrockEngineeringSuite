# AUDIT-0411 — Classic PCAP import

P2-B03 adds `import pcap` to the existing offline importer. The
[PCAP format draft, revision 07](https://datatracker.ietf.org/doc/html/draft-ietf-opsawg-pcap-07)
describes the 2.4 file header, byte-order and timestamp magic values,
record lengths and link-layer type field. The importer accepts both byte
orders and microsecond and nanosecond timestamps. It retains the full
link-type word and exposes the low 16-bit link type without interpreting
the frame. The entire source remains available as the first observation.

The reader rejects incomplete headers and frames, invalid fractions,
zero snapshot length and records exceeding the snapshot or import limit.
It preserves a captured length greater than the reported original length
as an inconsistency. Source offsets, bytes and timestamps remain available
when the capture timeline needs a backwards-clock adjustment.

Synthetic tests cover the four magic values, unknown link types, exact
bytes and offsets, source digest, clock changes, malformed inputs and a
streamed 20,000-record input. The CLI test checks the import and raw
inspection path. No live capture or network decoding is involved.
