# AUDIT-0357 - Add CLI Bedrock version profiles

- Commit subject: `feat: add CLI Bedrock version profiles`
- Change type: runtime
- Runtime impact: yes

## Intent and scope

Expose exact bundled profile selection through the CLI's global `--bedrock-version` option. Report the profile ID, channel, game version and protocol in the version command.

## Evidence and provenance

The CLI resolves the selection before command dispatch using the shared [profile resolver](../../internal/bedrockprofile/resolve.go). Unsupported versions, raw protocol numbers and duplicate options fail before network activity.

## Validation

CLI tests cover the default, exact version and ID, invalid values, missing values and duplicate options. The canonical formatter and `tools/quality.ps1 -LowMemory` passed, including builds and static analysis. Staged whitespace was checked before commit.

## Live validation

No live session was run. For a smoke check, run the bundled profile against The Hive with `run --packs-only` and `--decrypt-resource-packs`. Confirm the login and pack exchange use the selected protocol and retain a closed capture if the exchange fails. This option does not establish world spawn.

## Limitations and follow-up

Only the bundled runtime is exposed until the installation workflow is available. Selection does not change packet handling or capture schema.
