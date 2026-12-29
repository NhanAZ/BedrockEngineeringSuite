# AUDIT-0368 - Define agent CLI schemas

- Commit subject: `docs: define agent CLI schemas`
- Change type: documentation and schema fixtures
- Runtime impact: none

## Evidence and scope

The schema document describes existing structured CLI outputs and scenario
inputs. It includes the capture event and inspection summary, simulation and
network Golem messages, verification, analysis, import and export results.
The guide records process outcomes, partial output, error formats, limits,
pagination and version policy.

Some nested analysis and plugin data remains open because its shape depends
on the observed operation. Formats without a wire version are identified as
such. MCP has a separate transport and is covered by P1-B07.

## Validation

The schema test resolves each named definition and validates representative
values marshalled from the current Go types. The canonical quality gate
also checks formatting, tests and static analysis. No runtime schema
negotiation or command behavior changed.
