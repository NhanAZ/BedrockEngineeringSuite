# AUDIT-0354 - Define Bedrock version profiles

- Commit subject: `feat: define Bedrock version profiles`
- Change type: internal schema
- Runtime impact: no

## Intent and scope

Define the catalog, profile, runtime and platform artifact metadata in `internal/bedrockprofile`. Document the selection and trust boundaries in [the profile guide](../bedrock-profiles.md).

## Evidence and provenance

The [runtime decision](../decisions/0027-versioned-suite-runtimes.md) selects signed suite runtimes. The schema permits multiple exact game versions to share a runtime with a matching protocol. The test versions and artifact digests are synthetic and make no compatibility claim.

## Validation

Focused tests cover JSON round trips, shared runtimes, missing or conflicting metadata, duplicate identifiers and platforms, unsafe filenames and invalid digests. The canonical formatter and `tools/quality.ps1 -LowMemory` passed, including build, static analysis and vulnerability checks. The staged whitespace check passed before commit.

## Limitations and follow-up

Structural validation does not verify signatures or download artifacts. Catalog generation and installation remain separate roadmap tasks. No network session or capture behavior changed.
