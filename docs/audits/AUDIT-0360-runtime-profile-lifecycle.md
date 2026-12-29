# AUDIT-0360 - Manage installed Bedrock runtimes

- Commit subject: `feat: manage Bedrock runtime profiles`
- Change type: runtime and profile management
- Runtime impact: yes

## Intent and scope

Keep installed builds until explicitly removed. Update one profile only after the new signed build passes verification. Retain its previous build for rollback. Explicit selections can also use an installed build of the bundled profile, while the default remains bundled.

## Evidence and provenance

The existing HTTPS installer remains the only download path. The shared manager verifies installed manifests and artifacts, records per-profile active and previous builds, and serializes mutations with operating-system file locks. Removal requires a specific runtime ID and refuses to remove an active build when another installed build must be selected first.

## Validation

The synthetic signed HTTPS fixture covers update, independent profile selection, rollback, removal, a rejected tampered update, and competing manager locks. The canonical formatter and `tools/quality.ps1 -LowMemory` are the project-wide checks for this change.

## Live validation

No public server session was run. With a trusted installed build, run a packs-only session against The Hive with pack decryption enabled. Confirm the selected profile and pack exchange in the closed capture, then verify rollback selects the previous build. Packs-only stops before world spawn.

## Limitations

Production updates require a separately trusted publisher key and signed artifacts. A damaged installation blocks management until repaired or manually removed by the operator. Desktop lifecycle controls are tracked separately.
