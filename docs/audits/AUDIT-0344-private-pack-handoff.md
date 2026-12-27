# AUDIT-0344 - Clarify private pack handoff and cleanup

- Commit subject: `Clarify private pack handoff and cleanup`
- Change type: `documentation`
- Runtime impact: `no`

## Intent

Clarify the authorized private destination, avoid unsupported blanket audio
exclusions, and remove unnecessary task-created local copies after verification.

## Scope

Update the agent guide, snapshot handoff and release cleanup instructions.
Keep rights checks, destination verification and preservation of unverified
or pre-existing evidence in place. No runtime behavior changes.

## Evidence and provenance

The previous handoff used an audio filename heuristic that the documentation
did not require. The maintainer clarified that NhanAZ-Assets repositories are
private and local retention was not requested. The handoff already required
private visibility and independent hash verification.

## Validation

- `tools/format.ps1` and `tools/quality.ps1 -LowMemory` passed, including
  tests, builds, static analysis, license checks and vulnerability scanning.
- `git diff --check` passed.
- Live validation: `not_observed`
- Capture or report: none

## Limitations and follow-up

No runtime impact. Private visibility does not establish content rights.
Existing partial snapshots and local artifacts are unchanged by this edit.
