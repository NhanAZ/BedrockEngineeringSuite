# AUDIT-0413 — Imported RakNet field observations

P2-B05 extends the existing `inspect --format fields` and viewer byte
highlighting to imported link-layer frames. It reuses the existing RakNet
wire reader. Source digest, record number and file offsets identify each
frame. The original blob and timestamps are unchanged.

The [wire field research](../research/wire-fields.md) identifies the IANA
link types, libpcap cooked headers and IP/UDP specifications. Ethernet,
raw IP, IPv4, IPv6 and Linux cooked headers are supported. Bounded VLAN and
IPv6 extension traversal stops on malformed data. IP fragmentation, unknown
links and unrelated UDP produce diagnostics. Checksums, encrypted contents,
endpoint roles and delivery are not established.

Synthetic unit tests cover supported links, VLAN, IPv6 extensions, malformed
lengths and fragmentation. The fuzz target checks span bounds. CLI integration
tests import and inspect a PCAP. A Chromium test opens an imported frame and
selects a RakNet field in the byte viewer. The full project quality gate
and clean-build browser check are recorded with the commit.
