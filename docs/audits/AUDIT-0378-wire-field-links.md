# AUDIT-0378 - Bidirectional wire field links

- Commit subject: `feat(viewer): link packet fields and byte spans`
- Change type: local viewer and derived inspection
- Capture schema and runtime traffic are unchanged.

The viewer derives the packet view and measured spans from the same complete
raw event. It does not associate a separate decoded event by value or timing.
Only paths present in the bounded view and covered by a measured span are
interactive. Unsupported, truncated and failed decodes remain unlinked.
Multiple spans can be selected individually in the byte inspector.

Synthetic tests cover measured offsets, failed and truncated decoding,
nested and repeated values, and the bounded field tracer. Chromium checks
exercise keyboard activation, byte selection, return focus to a nested
field and failed decoding. The clean committed build is checked separately.
