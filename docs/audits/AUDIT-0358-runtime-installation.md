# AUDIT-0358 - Install a selected Bedrock runtime

- Commit subject: `feat: install selected Bedrock runtime`
- Change type: runtime management
- Runtime impact: internal installer only

## Intent and scope

Add the [shared installer](../../internal/bedrockprofile/install.go) needed by the desktop profile selector. Complete P1-A06 first because the P1-A05 download action needs a working verification and installation path.

## Evidence and provenance

The installer verifies the signed manifest using a caller-supplied trusted key, selects the exact profile and current platform, then verifies the downloaded artifact's digest and Go build revision. HTTPS redirects are bounded and cannot downgrade to HTTP. A staged directory is published by rename.

## Validation

The synthetic signed-build test uses a local TLS server. It covers selection of only the current platform, idempotent reuse, modified installations, invalid downloads, cancellation, unsupported profiles and insecure URLs or redirects. The canonical formatter and `tools/quality.ps1 -LowMemory` passed. Staged whitespace was checked before commit.

## Limitations and follow-up

No production publisher key or remote catalog is configured. The installer does not activate a profile or replace existing installations. Desktop integration remains in P1-A05. No network protocol or live server behavior changed.
