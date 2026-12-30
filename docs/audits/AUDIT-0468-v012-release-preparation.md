# AUDIT-0468 — Prepare v0.12.0

- Commit subject: `chore(release): prepare v0.12.0`
- Change type: release preparation and archive producer compatibility
- Base revision: `56f44f12e16b7d01ea285af9763fe509b9ce9e2c`

## Scope

The release adds the Golem CI workflow and its local and standalone examples.
The [acceptance audit](AUDIT-0467-golem-ci-acceptance.md) records the hosted
checks and their limitations. The completed roadmap is removed at the
maintainer's request. Historical references point to the previous roadmap
revision. The obsolete roadmap instruction is removed from `AGENTS.md`.

The archive utility accepts the new 0.12.x producer version. The capture
schema and import contract are unchanged. Version acceptance tests include
the new version and the next unsupported minor version. The release
changelog and citation metadata identify 0.12.0.

## Validation

Run the project quality gate before committing. The release workflow requires
the stamped producer compatibility check, Windows builds, exact-revision
six-server validation and published asset verification. These results belong
to the release validation reports and release record.
