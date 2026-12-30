# AUDIT-0446 — Passive capture support

P3-B01 documents the Windows, Linux and macOS permission and interface
requirements, capture fidelity limits and redistribution boundaries. The
initial design uses an operator-installed `dumpcap` process without automatic
installation or privilege escalation. Native integrations remain possible
future work. The source review is in [passive capture research](../research/passive-capture.md).

This is a documentation decision. No live capture or platform driver test is
claimed by this audit.
