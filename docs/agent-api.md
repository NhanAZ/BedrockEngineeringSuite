# Agent API

Bedrock Engineering Suite exposes agent workflows through the CLI's
structured formats and Golem's local MCP server. Use the interface that
matches the host's transport and lifecycle requirements.

See the [tested integration examples](../examples/agent/README.md) for CLI,
MCP and Go SDK clients.

For in-process Bedrock connections, see the [versioned Go client session API](go-session-api.md).
The [SDK support matrix](agent-sdk-support.md) covers Go, TypeScript, CLI and MCP.

| Interface | Contract | Reference |
| --- | --- | --- |
| CLI JSON and JSON Lines | Named definitions in the v1 schema document, with wire identities where available | [CLI formats](agent-cli.md) and [JSON Schema](schemas/agent-cli-v1.json) |
| Golem MCP | `bedrock-engineering-suite.mcp.v1`, advertised by `agent_contract` and tool metadata | [MCP tools](golem-mcp.md#tool-contract) |
| Go | `github.com/NhanAZ/BedrockEngineeringSuite/api/v1` | [Go SDK](#go-sdk) |

## Go SDK

The v1 package runs a trusted suite executable selected by the caller.
It provides capture verification, a typed analysis summary and finite
Golem network scenarios. Network responses retain their operation-specific
JSON in `Result`. Select exactly one `ProfileSelection` using an exact
profile ID or `CurrentDefault: true`. The latter explicitly chooses the
executable's default. Network transfer following defaults to false in
the SDK. Device authentication follows the CLI's local account policy.

Pass a context with a deadline to each call. Cancellation terminates the
subprocess and can leave an incomplete capture. Completed results may
accompany errors. Use `errors.As` for `CommandError` and
`ResponseError`, and `errors.Is` for context errors or `ErrOutputLimit`.
Command diagnostics can contain private information. Network results can
contain server text and forms. Review both before sharing.

The SDK bounds each command's stdout to 32 MiB and stderr to 64 KiB.
It also bounds the serialized scenario to 32 MiB. A limit error can
leave partial output. A cancelled or failed action may already have
had effects. Inspect the capture before retrying.

Only the exported v1 package has a Go compatibility contract. A future
incompatible API uses a new package version. The CLI executable must
support the wire contracts described here.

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
