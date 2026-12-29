# AUDIT-0352 - Verify Bedrock Realm target support

- Commit subject: `research: verify Bedrock Realm target support`
- Change type: research
- Runtime impact: no

## Intent and scope

Resolve P0-D01 by examining the official Realm invitation and account requirements alongside the bundled Go and pinned Prismarine implementations. Record the [feasibility result](../research/bedrock-realm-target.md) and the conditional P2-D08 dependency.

## Evidence and provenance

The research identifies the observed endpoint paths, audience, version header, error handling and transport variants in source. Microsoft documents general Xbox authentication and the official client workflow. A supported public Realms API contract and a current live join were not established.

## Validation

The linked source revisions and first-party pages were inspected. The canonical formatter and `tools/quality.ps1 -LowMemory` passed. The staged whitespace check passed before commit.

## Limitations and follow-up

No account-backed request was made. Realm selection remains blocked until supported access and an owner-authorized join are verified. No runtime behavior changed.
