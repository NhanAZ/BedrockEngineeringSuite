# AUDIT-0356 - Resolve a pinned Bedrock version profile

- Commit subject: `feat: resolve pinned Bedrock version profile`
- Change type: internal runtime selection
- Runtime impact: no existing command behavior changed

## Intent and scope

Add exact bundled and installed profile resolution in [bedrockprofile](../../internal/bedrockprofile/resolve.go). Reject unavailable, archived and ambiguous selections before any network activity.

## Evidence and provenance

The bundled profile uses the compiled protocol constants. Installed resolution checks the signed manifest, catalog agreement, current platform, executable digest and clean source revision. Only the selected platform artifact must be present.

## Validation

Tests cover the bundled default and exact selections, unsupported and ambiguous versions, missing installations, altered catalog metadata and a modified executable using the synthetic signed build fixture. The canonical formatter and `tools/quality.ps1 -LowMemory` passed after resolving a static analysis finding in the temporary test fixture. Staged whitespace was checked before commit.

## Limitations and follow-up

The CLI and desktop do not yet expose selection. The resolver returns a verified path and does not install or launch a runtime. Installation and safe activation remain separate roadmap tasks.
