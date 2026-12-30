# AUDIT-0447 — Passive interface capture

- Commit subject: `feat(capture): add passive interface capture`
- Change type: `capture`
- Runtime impact: `yes`

## Intent and scope

Add an independent CLI workflow for recording frames from one explicitly
selected local interface through an operator-installed dumpcap. The proxy and
its capture path remain unchanged. The suite neither forwards traffic nor
installs drivers or elevates privileges.

## Evidence and provenance

The [backend review](../research/passive-capture.md) documents the supported
capture boundary and platform requirements. The implementation reuses the
classic PCAP reader and the canonical recorder. Versioned frame metadata
retains source clock ticks, link type, lengths and truncation. Raw frame blobs
retain the bytes delivered by the backend.

## Validation

- Automated checks: Synthetic dumpcap subprocess tests cover selection, denied
  access, interface loss, partial-record cancellation and 2,500 frames. Tests
  verify recorded bytes, timestamps, truncation and capture integrity.
  `tools/format.ps1`, `tools/quality.ps1 -LowMemory` and `git diff --check`
  are the pre-commit gates.
- Live validation: not_observed. No installed dumpcap or capture driver was
  available on the Windows development host.
- Capture or report: synthetic test fixtures only.

## Limitations and follow-up

The PCAP stream does not report drop counts. Cancellation can leave buffered
frames unread. OS and driver behavior can change link-layer visibility. The
backend listing format can change between Wireshark releases and is rejected
if unsupported.

For live validation, install the platform capture tools, list local interfaces,
select the authorized loopback interface and send synthetic loopback traffic.
Stop capture, verify the capture and inspect `interface.frame` blobs and source
timestamps. If it fails, retain the failed capture and backend diagnostic
privately. No Bedrock server connection is needed.
