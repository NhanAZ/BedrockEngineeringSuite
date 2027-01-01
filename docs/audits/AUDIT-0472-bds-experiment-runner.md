# AUDIT-0472 - Add managed GameTest experiment runner example

- Commit subject: `Add managed GameTest experiment runner example`
- Change type: `tooling`
- Runtime impact: `no`

## Intent and scope

Provide a reproducible way to run bounded GameTest steps on existing disposable
BDS instances. The example uses the Golem MCP lifecycle, checks newly appended
log markers and optional JSON values, and writes a resumable status report.
Synthetic tests run in Golem CI. The suite runtime and capture formats are unchanged.

## Evidence and provenance

The VanillaTrees workflow uses repeated server experiments and checkpoints.
This example independently uses the existing managed BDS tools. It does not
import plugin source. A local MCP initialization and empty-root smoke check
confirmed the example's connection to the suite.

## Validation

- Automated checks: synthetic Python tests for validation, log handling and
  checkpoint identity and resume passed. `tools/quality.ps1 -LowMemory` passed
  with the example present.
- Live validation: `not_observed`. No authorized BDS instance was available.
- Capture or report: none.

## Limitations

Operators prepare disposable worlds, packs and settings, reset failed cases
before retrying, and enforce any OS resource quotas. Checkpoint identity covers
the manifest, suite executable and BDS build, and does not hash world contents.
GameTest scripts must emit meaningful results for the runner to assert.
