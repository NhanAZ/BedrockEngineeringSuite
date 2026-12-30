# AUDIT-0451 — Runtime metadata verification

- Commit subject: `test(release): verify Bedrock runtime metadata`
- Runtime impact: none

## Evidence

The [catalog verifier](../../internal/bedrockprofile/manifest.go) checks the
publisher signature over exact manifest bytes, exact manifest and signature
names, artifact size and SHA-256, Go command, platform and clean Git revision.
The [installed resolver](../../internal/bedrockprofile/resolve.go) additionally
checks catalog agreement and selects the current platform. The
[CLI worker check](../../cmd/bedrock-engineering-suite/runtime_profile.go)
queries the compiled profile before launching a session.

Synthetic signed manifests exercise altered names, signatures, hashes, sizes,
platforms and revisions. A locally built suite worker exercises the compiled
profile check for matching and mismatched versions, protocols, channels and IDs.
The catalog generator remains non-executing.

## Validation

The focused Go tests passed on Windows. The project quality gate is run before
commit. No production publisher key or published runtime is supplied by these
tests. Foreign-platform binaries are inspected for build metadata, not executed
on the host.
