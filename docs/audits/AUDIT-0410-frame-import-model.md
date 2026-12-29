# AUDIT-0410 - Frame import model

Commit subject `feat(import): define source-preserving frame records`.

The internal frame contract is based on the
[PCAP format draft](https://datatracker.ietf.org/doc/html/draft-ietf-opsawg-pcap-07)
and [PCAPNG format draft](https://datatracker.ietf.org/doc/html/draft-ietf-opsawg-pcapng-05).
The PCAP header contains a link-type word with additional information.
PCAPNG scopes interface IDs to a section and can specify binary or decimal
timestamp resolution and a signed seconds offset. A Simple Packet Block
uses the first interface and carries no timestamp.

The model records the source SHA-256 and size, packet ordinal, absolute
header and data offsets, link type, snapshot length, applicable section,
interface and block type, and exact source timestamp ticks and resolution.
Classic PCAP retains the complete link-type word. A PCAPNG Simple Packet
Block marks its interface as implicit. Unsupported link types remain valid.

`CaptureRecord` references the original `import.source` event and stores the
captured bytes as a `link_layer_frame` blob. It adds no network headers.
The recorder clock remains separate from source time. Truncation and an
original length smaller than the captured length are explicit metadata.
The latter is retained because both drafts allow such lengths when copying
existing files.

Synthetic tests verify byte-preserving capture storage, exact large ticks,
negative offsets, unknown link types, missing timestamps, inconsistent
lengths and rejected metadata. File parsing and CLI selection remain
separate work in P2-B03 and P2-B04.
