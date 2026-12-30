# AUDIT-0449 — Live map cache bounds

- Commit subject: `feat(world): bound live map cache`
- Change type: `runtime`
- Runtime impact: `yes`

## Intent and scope

Long-running live maps must retain a bounded amount of reconstructed terrain.
The live-only cache evicts least recently observed sections when it reaches
512 sections or 512 layers. The cache for section blobs is limited to 1,024
entries and 16 MiB. Terrain decoding is limited to 4,096 section reads per
event. Biomes, actors and other data remain available in the original capture.

## Evidence and provenance

The live map previously used the offline world limits and retained cached
section bodies across the session. The new limits apply only to the live
reconstruction. Recent eviction markers and issues are bounded to 1,024 and
64 respectively. A partial update does not clear a section's eviction marker.
The desktop reports evictions, expired markers and recent issues.

## Validation

- Automated checks: Synthetic tests cover LRU ordering, layer and byte limits,
  marker expiry, partial updates, and original event and blob integrity.
  Desktop Chromium tests cover the eviction notice. Run
  `tools/format.ps1`, `tools/quality.ps1 -LowMemory`,
  `tools/build-desktop.ps1`, desktop browser tests and `git diff --check`.
- Live validation: not_observed. No public server session was used.
- Capture or report: synthetic fixtures only.

## Limitations and follow-up

Expired markers can appear as unknown areas. Evicted cache blobs can prevent
later sections from being reconstructed. These are view limitations and do
not remove capture events. The limits bound retained terrain data, with
additional temporary allocations for decoding and rendering.

For live validation, follow an authorized lobby capture through multiple
observed chunks. Pan to an evicted area and check its marker, then verify the
closed capture still contains the original events and blobs. Retain the
private capture and diagnostics if the view stops updating.
