# AUDIT-0359 - Select Bedrock profiles in the desktop workspace

- Commit subject: `feat(desktop): select Bedrock version profile`
- Change type: runtime and desktop
- Runtime impact: yes

## Intent and scope

Add the Settings selector, signed manifest inspection and installation controls. Persist the selected profile ID and pass it to the CLI. The CLI verifies and launches the selected installed suite runtime for the command.

## Evidence and provenance

The shared installer verifies publisher signatures, platform artifact hashes and Go build provenance. The CLI checks the worker's reported profile and protocol before launching a session. The desktop and CLI use the same build-time public key. Unconfigured builds expose only the bundled profile. Archive commands retain their existing producer boundary.

## Validation

The synthetic TLS fixture checks remote inspection, selected installation and installed resolution. CLI tests cover worker output and exit codes. The canonical formatter and `tools/quality.ps1 -LowMemory` passed. A clean desktop build from `6eb732762449e3cdc0177eaf01c64d5232433843` passed its Go checks and all five Chromium workspace tests with no console errors.

An offline smoke check built the real suite worker from that revision and a host with synthetic version constants. A temporary signing key authenticated the worker manifest. Dispatch succeeded, and a signed protocol mismatch and a modified executable were rejected. The host overlay was a test fixture and provides no evidence of support for the synthetic protocol. This audit-only update follows the tested revision.

## Live validation

No public server session was run. For a live smoke check, select an independently verified installed profile and run a packs-only session against The Hive with pack decryption enabled. Confirm the advertised version and pack exchange in the closed capture. Packs-only stops before world spawn.

## Limitations and follow-up

No production publisher key or additional signed runtime is included. The live download workflow requires a publisher to provide both. Profile removal, rollback and desktop lifecycle controls remain separate roadmap tasks.
