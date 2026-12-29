# AUDIT-0379 - Selected byte range export

- Commit subject: `feat(viewer): export selected packet bytes`
- Change type: local viewer export
- Capture schema and runtime traffic are unchanged.

The export uses the exact selected preview bytes. Manual ranges must be
nonempty and fully available. Edits must be applied before export. UTF-8
decoding is strict and preserves a leading byte order mark. Download and
clipboard actions produce the selected representation without writing to
the capture.

Node tests cover all formats, bounds, invalid and partial UTF-8, and unchanged
input bytes. Chromium checks select a range, reject invalid UTF-8, verify
the downloaded hex content and reject an out-of-preview range.
