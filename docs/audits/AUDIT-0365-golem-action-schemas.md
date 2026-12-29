# AUDIT-0365 - Define common Golem action schemas

- Commit subject: `feat(golem): define shared action schemas`
- Change type: adapter contract
- Runtime impact: capability metadata and companion packaging

## Evidence and scope

The existing PHP action dispatch and argument checks define the supported
operations. The common JSON Schema describes a subset of those requests,
inventory and equipment views, and optional observation projections for
attributes, effects and entity links. The companion does not advertise the
optional observation actions. The schema is embedded in Go and packaged
unchanged in the companion PHAR.

The in-tree gophertunnel attribute, effect and link types inform the
projection fields. No wire codec or server action implementation changes.
The existing adapter remains the authority for runtime support and validation.

## Validation

Go tests validate accepted and rejected requests and observation projections.
The PHP fixture compares common action names, scopes and argument names with
the actual dispatch tables. The package check compares the PHAR schema bytes
with the source. The canonical quality gate covers these checks.
The first full run encountered a Windows sharing violation in the existing
mailbox fixture. The full gate passed on retry. P1-B03 covers conformance
fixture reliability.

## Live validation

No server session was run for this contract change. On a disposable PMMP
server, rebuild the companion, request capabilities and compare the schema
identity. Exercise spawn, movement, chat and inventory on a simulated player.
Retain the journal and server log if the reported capabilities or results
differ from the contract.
