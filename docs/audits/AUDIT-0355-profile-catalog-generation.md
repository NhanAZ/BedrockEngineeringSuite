# AUDIT-0355 - Generate a verified Bedrock profile catalog

- Commit subject: `build: generate Bedrock version catalog`
- Change type: build tooling
- Runtime impact: no

## Intent and scope

Add an offline [catalog generator](../../tools/profile-catalog/main.go) and shared [manifest verification](../../internal/bedrockprofile/manifest.go). Emit only profiles backed by signed manifests and matching suite artifacts.

## Evidence and provenance

The verifier checks Ed25519 signatures against a separately supplied trusted key, SHA-256 and size, Go command identity, platform and clean Git revision. It rejects duplicate JSON keys, unknown fields and conflicting catalog entries. The publisher's signature binds the profile and artifact metadata.

## Validation

The integration test builds a synthetic Go command in a temporary Git repository and signs its manifest with a temporary test key. It exercises successful generation, duplicate runtimes, an untrusted key, wrong revision, platform and digest, and tampered content. The canonical formatter and `tools/quality.ps1 -LowMemory` passed after resolving three static analysis findings. An earlier full run encountered a transient DNS failure in the existing Windows proxy interruption test. Its focused rerun and the final full gate passed. Staged whitespace was checked before commit.

## Limitations and follow-up

The test command and signing key are synthetic. No production publisher key, published runtime or live server is used. Installing and trusting downloadable artifacts remains a separate lifecycle task.
