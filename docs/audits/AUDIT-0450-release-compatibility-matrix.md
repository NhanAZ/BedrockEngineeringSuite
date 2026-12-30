# AUDIT-0450 — Release compatibility matrix

- Commit subject: `docs: publish release compatibility matrix`
- Change type: `documentation`
- Runtime impact: `no`

## Intent and scope

Publish a single reference for Bedrock profiles, suite build targets, BDS
builds and Golem adapter evidence. Link it from the profile and release guides.

## Evidence and provenance

The matrix uses the bundled profile constants, the `v0.10.0` Git tag,
the historical codec reviews, the BDS compatibility record and the pinned
Golem server ledger. It distinguishes source revisions from tested release
builds, and configured platform jobs from native execution.

## Validation

- Automated checks: Local document links and the project quality gate are
  checked before commit.
- Live validation: not_observed. This documentation change performs no server
  sessions.

## Limitations and follow-up

Historical profile references do not provide signed installable runtimes.
Server protocol numbers alone do not prove adapter conformance. Update the
matrix when new release or server evidence becomes available.
