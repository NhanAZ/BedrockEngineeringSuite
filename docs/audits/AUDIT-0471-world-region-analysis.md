# AUDIT-0471 - Add world-region analysis example

- Commit subject: `Add world-region analysis example`
- Change type: `tooling`
- Runtime impact: `no`

## Intent

Provide a reusable example for comparing bounded regions and measuring observed
variation in structure experiments.

## Scope

The example consumes `world-blocks` JSON Lines from closed world saves. It
captures named block states, compares known cells, optionally groups changes and
reports novelty across complete samples. It adds synthetic tests to Golem CI.
The world reader and capture formats remain unchanged.

## Evidence and provenance

The existing world export retains section addresses, palettes and source IDs.
The VanillaTrees workflow uses separate scripts for structure comparisons and
novelty analysis. This example independently implements a bounded projection of
the exported data and does not import plugin source.

## Validation

- Automated checks: `python -B -m unittest discover -s examples/world-analysis -v`
  passed. `tools/quality.ps1 -LowMemory` passed with these changes present.
- Live validation: `not_observed`. Tests use synthetic exports.
- Capture or report: none.

## Limitations and follow-up

Missing and unresolved cells remain unknown. The example does not compare
biomes, verify seeds, normalize rotations or establish statistical saturation.
Use matching world settings and consistent closed copies. Source IDs and
boundary counts remain available for review. No runtime behavior changes.
