# AUDIT-0362 - Record the selected Bedrock profile

- Commit subject: `feat(capture): record Bedrock version profile`
- Change type: capture provenance
- Runtime impact: yes

## Intent and scope

Record the selected local profile, game version, protocol, suite runtime identity and available decoder revision for proxy and Golem sessions. Preserve raw evidence independently of profile metadata.

## Evidence and compatibility

The CLI supplies the same values to both capture paths. An installed worker receives the identity from the verified runtime manifest. Bundled builds use an immutable build revision when available. Session start events carry the recorded profile. The existing v1 options map and event data remain compatible with older readers, and historical captures are unchanged. Missing metadata remains unknown.

## Validation

Synthetic tests cover bundled and installed identities, mismatched worker metadata, the proxy pack exchange, Golem capture, and raw-byte preservation with missing or unsupported metadata. The canonical formatter and project quality gate are used before committing.

## Live validation

No public server session was run. Run a packs-only session against The Hive using an installed trusted runtime with pack decryption enabled. Compare the manifest and `proxy.start` profile with the selected build and inspect the negotiated version separately. If the flow fails, retain the closed capture and diagnostic log. Packs-only stops before world spawn.
