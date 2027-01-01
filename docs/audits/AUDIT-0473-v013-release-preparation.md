# AUDIT-0473 - Prepare v0.13.0

- Commit subject: `Prepare v0.13.0 release candidate`
- Change type: `release preparation`
- Runtime impact: `yes`, pack archive producer version acceptance

## Scope

Prepare the minor release for controlled Golem testing and the world-region
and GameTest examples introduced after v0.12.0. Update the changelog, citation
and coverage record. Extend the pack archive companion's explicit producer
version range to 0.13.x, with boundary tests for 0.13.0 and 0.14.0.

## Validation

- `tools/format.ps1` completed without unrelated changes.
- `go test ./cmd/bedrock-pack-archive` passed.
- The release candidate requires a fresh quality gate, stamped desktop build,
  producer compatibility checks, CI and the six-server live matrix before publication.
