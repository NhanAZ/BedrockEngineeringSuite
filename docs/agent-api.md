# Agent API

Bedrock Engineering Suite exposes agent workflows through the CLI's
structured formats and Golem's local MCP server. Use the interface that
matches the host's transport and lifecycle requirements.

| Interface | Contract | Reference |
| --- | --- | --- |
| CLI JSON and JSON Lines | Named definitions in the v1 schema document, with wire identities where available | [CLI formats](agent-cli.md) and [JSON Schema](schemas/agent-cli-v1.json) |
| Golem MCP | `bedrock-engineering-suite.mcp.v1`, advertised by `agent_contract` and tool metadata | [MCP tools](golem-mcp.md#tool-contract) |
| Go | The typed SDK is tracked separately in P1-B11. Internal packages are implementation details. | [Roadmap](roadmap.md#p1-b-stabilize-golem-and-agent-contracts) |

## Compatibility and migration

Check the format identity where the response provides one. Formats without
a wire identity are associated with the schema document version. Keep
stderr separate from structured CLI output and check the process exit
code even when records have already been written. MCP hosts can discover
the available tools and schemas at startup.

Within a version, consumers should tolerate additional output fields and
preserve unknown observation values and error codes. The scenario
readers reject unknown request fields. A new required field, changed
field meaning, or removed operation requires a new contract version and
migration notes. Select the new version explicitly where supported and
validate it against synthetic data before switching production workflows.

The executable release number, Bedrock game version and agent contract
version have separate meanings. Select or verify the exact Bedrock
profile for network sessions. See [profile selection](bedrock-profiles.md)
for runtime availability and installation. Authentication and private
capture handling follow the linked interface guides.
