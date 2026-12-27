# AUDIT-0343 - Document pack destination decisions

## Scope and reason

Document how to choose a NhanAZ-Assets repository for independent servers
and a folder for confirmed child routes. The existing handoff described
evidence reconciliation but did not name the organization or explain when
to ask the developer about uncertain ownership. Link the decision from the
collection guide and agent instructions.

## Evidence and limits

The maintainer identified Snowball Showdown and HappyBedrock as independent
servers and supplied the HappyBedrock endpoint. Snowball Showdown's current
selector remains unverified. Historical collection evidence does not establish
current routing for every displayed name. No repository was created and no
pack was uploaded by this documentation change. Runtime behavior is unchanged.

## Validation

The canonical formatter, `tools/quality.ps1` and `git diff --check` passed.
Static analysis reported zero issues and the vulnerability scan reported no
vulnerabilities. Live validation is tracked separately because this change
does not alter runtime behavior.
