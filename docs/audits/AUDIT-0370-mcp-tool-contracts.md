# AUDIT-0370 - Version MCP tool contracts

- Commit subject: `feat(mcp): version agent tool schemas`
- Change type: MCP contract and runtime behavior
- Runtime impact: yes

## Evidence and scope

The server exposes `agent_contract` and identifies each tool and successful
result with v1 metadata. Tool discovery includes output schemas alongside
the existing SDK-generated input schemas. Network session tools report
the compiled runtime profile. An optional exact profile ID on
`connect_server` rejects mismatches before connection setup.

Capture profile metadata is returned only when recorded in the manifest.
Existing tool names and calls without a profile argument remain valid.
The guide documents mode, authentication, cancellation, limits and
compatibility behavior.

## Validation

The MCP discovery test checks version metadata, output schemas, profile
identity and rejection before capture creation. Existing MCP tests cover
capture and simulation discovery and network setup. The loopback profile
test connects with an explicit profile ID and checks the reported identity.
Focused tests and static analysis passed. The canonical quality gate covers
the project.

## Live validation

Use a disposable loopback server and the selected Bedrock profile. Call
`agent_contract`, then `connect_server` with the reported profile ID.
Check the profile in the result metadata, query the report and close
the session. Retain the capture and local diagnostics on failure.
No public server was used for this change.
