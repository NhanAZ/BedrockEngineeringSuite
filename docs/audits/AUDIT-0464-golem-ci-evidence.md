# AUDIT-0464 — Strengthen Golem CI evidence

- Commit subject: `test: verify Golem event cancellation and network reports`
- Change type: test fixtures, CI reporting and documentation
- Runtime impact: none to the suite's protocol or capture implementation
- Base revision: `853f51ccdd6f07c471c289428ceaeb5649eefb89`

## Scope and evidence

The PHP fixture now emits both an uncancelled and a cancelled event. The
runner checks their distinct sequences in manifest order. This exercises the
actual cancellation field on both pinned PHP server targets.

The network workflow now exports a sanitized report from the existing Go
tests. It checks that required tests and subtests ran and passed, records
source hashes, revision, UTC times and observed client profile where available,
and reports capture verification separately. The report identifies a modified
worktree and excludes raw test output and captures.

Manual failure probes cover assertion, startup and scenario timeout failures.
Each intentionally fails the PocketMine job and retains sanitized diagnostics.
The routine negative tests also verify cleanup.

## Validation

- Local form and permission scenarios passed on both pinned PocketMine-MP
  and Axolotl-PM revisions, including both cancellation states.
- All four live negative tests passed on each PHP server target.
- The network report passed for loopback, forms, canonical capture, packs-only
  capture and session lifecycle. The canonical capture reported
  `stable-1.26.71`, protocol 2259. The local run recorded a modified worktree.
- Python report and runner tests, actionlint 1.7.7 and
  `tools/quality.ps1 -LowMemory` passed.

## Remaining verification

The hosted workflow and artifact downloads still require a push and manual
dispatches. Verify all three failure probes and the successful jobs on GitHub
before closing CI-10 and its dependent tasks. The authorized BDS job remains
opt-in. Local tests do not establish retail-client compatibility.
