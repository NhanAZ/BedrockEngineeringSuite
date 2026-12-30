# AUDIT-0452 — Release build evidence

- Commit subject: `docs: record Bedrock builds in release validation`
- Runtime impact: no

## Evidence and scope

The [release build record](../release-build-evidence.md) identifies the six
reports in the published v0.10.0 bundle. All identify the same tested suite
revision and negotiated client protocol. The tagged protocol constants establish
the bundled client version. The historical reports do not identify an exact
server software build or record a profile ID.

The report generator now preserves profile provenance from the capture when
available. It records an unknown server build unless the operator supplies a
build ID and independently reviewed HTTPS evidence. Format validation cannot
establish the truth of an operator's assertion. Historical reports are unchanged.

## Validation

Synthetic report tests cover recorded and missing profiles, supplied build
evidence and invalid evidence URLs. The project quality gate runs before commit.
No new live session was performed.

## Remaining work

P3-R03 remains open for exact, session-specific public server build evidence.
Neither the negotiated protocol nor a server label establishes that build.
