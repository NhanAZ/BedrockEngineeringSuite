# Protocol and agent runtime baseline

Recorded 2026-12-29 for P0-C01. This is a source inventory of the current suite. The [roadmap](https://github.com/NhanAZ/BedrockEngineeringSuite/blob/e772f191b68703014df4a9cc8facec68b1c45e70/docs/roadmap.md) tracks version profiles and versioned agent interfaces as future work.

## Bedrock runtime

The bundled [protocol constants](../../third_party/gophertunnel/minecraft/protocol/info.go) select Bedrock **1.26.71**, network protocol **2259**. The [root module](../../go.mod) replaces gophertunnel with the in-tree source and replaces go-raknet with the in-tree transport. The [protocol review](protocol-1.26.71.md) records the official version evidence.

The proxy, Golem network client and capture metadata use the compiled defaults. The CLI has no installed-profile selector or runtime download. A capture records protocol and game metadata in its options where available. Unknown packet IDs, decode errors and raw evidence remain representable through the [capture schema](../../internal/capture/schema.go). The [capture format](../capture-format.md) documents the observation boundaries.

## CLI and MCP contracts

| Surface | Current contract | Source and checks |
| --- | --- | --- |
| Golem mailbox CLI | `golem --data DIR` accepts one JSON request or JSON Lines. Requests carry `op`, optional `id`, `player` and `args`. Responses use `bedrockdebugproxy.golem.v1` with boot and transport identities, `ok`, tick and result or error. Exit 0 means success, 1 runtime failure and 2 invalid input. | [CLI](../../cmd/bedrock-engineering-suite/golem.go), [mailbox](../../internal/golem/client.go), [tests](../../internal/golem/client_test.go), [guide](../golem.md) |
| Golem network CLI | `golem network` accepts JSON Lines scenarios with `op`, optional `id` and operation-specific fields. Responses use `bedrockdebugproxy.golem.network.v1` with `id`, `ok`, `result` or `error`. Reports and captures have separate contracts. | [CLI](../../cmd/bedrock-engineering-suite/golem_network.go), [client](../../internal/golemnet/client.go), [tests](../../internal/golemnet/client_test.go), [guide](../golem-network.md) |
| Capture inspection | Canonical events and manifests use `bedrockdebugproxy.capture.v1`. Verification reports describe integrity and completeness separately. | [schema](../../internal/capture/schema.go), [verification](../../internal/capture/verify.go), [tests](../../internal/capture/verify_test.go) |
| MCP | `golem mcp` uses stdio and mutually exclusive capture, network or mailbox modes. The SDK derives tool input schemas from Go types. Tool names and arguments are defined in source and negotiated by MCP; the suite has no independent version identifier for each tool schema. The mailbox tool excludes PHP execution. | [server](../../cmd/bedrock-engineering-suite/golem_mcp.go), [packet tools](../../cmd/bedrock-engineering-suite/golem_mcp_packets.go), [tests](../../cmd/bedrock-engineering-suite/golem_mcp_test.go), [guide](../golem-mcp.md) |

The MCP dependency is pinned to go-sdk 1.9.1. The server advertises the suite build version as its implementation version. Network tools are available only in server mode. Capture tools read observed records. Mailbox mode exposes `simulate` with local server authority. Timeouts and input limits are enforced in the respective command implementations.

## Authentication and platforms

- Device authentication uses the selected local account and its cache-age policy. Interactive CLI flows may prompt for device login. MCP may refresh a usable cache and never starts interactive authentication. Run login separately when required. The [authentication guide](../authentication.md), [cache implementation](../../internal/authcache/cache.go) and [tests](../../internal/authcache/cache_test.go) describe the current behavior.
- `--auth none` is for controlled local servers. The proxy authenticates its downstream and upstream separately. The downstream unauthenticated option changes the local trust boundary. Credentials and private account labels must stay out of tool arguments and shared logs.
- The Windows x64 desktop distribution is the supported packaged GUI. The [quality workflow](../../.github/workflows/quality.yml) runs Go checks on Linux and Windows. macOS desktop packaging and native integration have no verified support in this baseline. See the [desktop guide](../desktop.md).

## Package boundaries

The suite currently exposes its user-facing operations through the CLI and MCP. Its Go implementation packages live under `internal/`, including `golem`, `golemnet`, `capture` and `analysis`. They are not a public Go SDK. The vendored protocol library is a dependency, not a supported suite API. P1-B and P2-E track the versioned contracts and public interfaces.

The inventory does not establish compatibility with a different Bedrock version or prove live login. The [network client tests](../../internal/golemnet/client_test.go), [MCP tests](../../cmd/bedrock-engineering-suite/golem_mcp_test.go) and [authentication tests](../../internal/authcache/cache_test.go) cover their respective local behaviors.
