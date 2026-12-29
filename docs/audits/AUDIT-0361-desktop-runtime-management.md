# AUDIT-0361 - Manage Bedrock runtimes in the desktop workspace

- Commit subject: `feat(desktop): manage Bedrock runtime profiles`
- Change type: desktop and runtime management
- Runtime impact: yes

## Intent and scope

Expose installed builds, their active and previous profile selections, and the shared manager's update, activation, rollback and removal operations in Settings. Removal requires confirmation. Failed verification leaves the current selection in place.

## Evidence and provenance

The desktop uses the same signed-manifest installer and lifecycle manager as the CLI. Explicitly installed builds of the bundled profile are shown as installed. The bundled default remains available separately. The inventory is verified before it is presented.

## Validation

The Windows desktop build, desktop Go tests and 21 command checks passed with a synthetic publisher key. Six Chromium workspace tests passed without console errors, including failed update, rollback and confirmed removal. The shared manager's signed HTTPS fixture covers actual artifact verification. The canonical formatter and `tools/quality.ps1 -LowMemory` passed. A clean detached checkout of `188bd2c` also passed the desktop build and all six Chromium tests. This audit-only update follows the tested revision.

## Live validation

No public server session was run. With a trusted installed runtime, select the profile and run a packs-only session against The Hive with pack decryption enabled. Verify the selected profile and pack exchange in the closed capture. This does not establish world spawn.

## Limitations

The browser tests use a simulated desktop bridge. Production downloads require an independently trusted publisher key and signed artifacts. Damaged installations must be repaired or removed manually before management can proceed.
