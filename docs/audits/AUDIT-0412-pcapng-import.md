# AUDIT-0412 — PCAPNG import

P2-B04 implements the existing frame contract for PCAPNG 1.0. The
[PCAPNG format draft, revision 05](https://datatracker.ietf.org/doc/html/draft-ietf-opsawg-pcapng-05)
describes section byte order, interface descriptions, Enhanced and Simple
Packet Blocks, and the legacy Packet Block in Appendix A.

The reader resets interface IDs at each section, retains link types even
when unsupported and preserves packet bytes without padding. Interface
timestamp resolution defaults to decimal microseconds. Options 9 and 14
provide the resolution and signed seconds offset. A Simple Packet Block
has no timestamp and implicitly uses interface zero. The legacy drop count
is retained. Unknown blocks and options remain in the original source.

The recorder timeline floors to nanoseconds while the source ticks remain
exact. Missing timestamps hold the timeline at its current value. The first
known timestamp anchors the timeline, with the Unix epoch used for a wholly
untimed file. Out-of-range timestamps fail preflight. Block and interface
limits bound memory use.

Synthetic tests cover mixed-endian sections, multiple interfaces, binary
and decimal clocks, signed offsets, all three packet block types, unknown
link types, exact bytes and offsets, invalid lengths, truncation, options
and declared section boundaries. The CLI test verifies raw inspection.
No live network traffic is involved.
