# AUDIT-0448 — Observed live world map

- Commit subject: `feat(desktop): show observed live world map`
- Change type: `runtime`
- Runtime impact: `yes`

## Intent and scope

The desktop workspace can follow terrain observations in a native capture.
It reads the append-only event stream through a capture cursor and applies
the existing world decoder to the primary client flow. The proxy and capture
writer are unchanged. No server requests are made.

## Evidence and provenance

The map uses recorded chunks, subchunks and block updates. It shows a fixed
eight-chunk window, selected dimension and the highest observed primary-layer
cell per column. Unknown columns and explicit all-air sections have distinct
markers. Network IDs are colored without assigning unverified block names.
The proxy's bridge and upstream channels are normalized for the same flow.

## Validation

- Automated checks: Synthetic capture tests cover flow separation, window
  limits, unresolved cells, incremental reading and capture integrity. The
  Windows desktop build, Go tests and 10 Chromium workspace tests passed.
  The project quality gate and `git diff --check` are also required.
- Live validation: not_observed. No public server session was used.
- Capture or report: synthetic fixtures only.

## Limitations and follow-up

The view cannot establish the actual surface where higher cells are
unobserved. Block names and custom palettes remain unresolved. Other flows
and subclients are excluded. Existing world reconstruction limits can stop
the map while the canonical capture continues. The next roadmap task bounds
the live cache and reports evictions.

To validate with an authorized live session, observe a normal lobby spawn
and incoming LevelChunk, SubChunk or UpdateBlock records. Open the active
capture in the desktop map and check that observed regions appear without
additional requests. Retain the private capture and map diagnostics if it
fails.
