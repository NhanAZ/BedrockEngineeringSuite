# Agent SDK support

The API version, suite executable version and Bedrock protocol are independent.
The following describes this checkout. Check the running executable and its
profile catalog before a network session. See [profile selection](bedrock-profiles.md).

| Interface | Operations | Bedrock selection | Platform scope |
| --- | --- | --- | --- |
| [Go client](go-session-api.md) | Connect, cancel, observe, close | Bundled `stable-1.26.71`, game 1.26.71, protocol 2259 | Go source, Windows and Linux test workflows. macOS live behavior unverified. |
| [Go listener](go-listener-api.md) | Listen, accept, identity, observe, Golem attachment | Same bundled profile | Same Go platform scope. Offline loopback exercised on Windows. |
| [Go executable SDK](agent-api.md#go-sdk) | Verify, analyze, finite network scenarios | Explicit profile ID or explicit current default | Requires a compatible suite executable on the host. |
| [TypeScript SDK](../sdk/typescript/README.md) | Verify, analyze, inspect pages, network scenarios, MCP capture and network tools | Exact profile ID for network operations | Node.js 24+, with a compatible suite executable. Windows and Linux CI workflows. |
| [CLI](agent-cli.md) | Structured capture, analysis, export and Golem scenarios | Global `--bedrock-version` for network operations | Source builds on supported Go platforms. Windows x64 release artifacts. |
| [MCP](golem-mcp.md) | Tool discovery, packet queries, network and server tools by mode | Runtime profile metadata and optional `connect_server.profile_id` | Local stdio process using a compatible suite executable. |

The bundled in-process Go adapters use the checkout's patched transport
dependencies. Follow the [Go module setup](go-session-api.md#building-a-go-consumer)
when embedding them. The executable interfaces can select other locally
installed, verified profiles when the executable supports them. Historical
captures retain their recorded profile or remain unassigned when provenance is
absent. A protocol number alone is not a profile selector.

The Go and TypeScript SDKs have their own contracts. Neither is a drop-in
replacement for another project's library API. The SDKs do not establish live
server compatibility. See [validation](validation.md) for release evidence.

## Synthetic examples

Run the [offline Go session](../examples/go-session/main.go) from the checkout
with `go run ./examples/go-session`. It starts a loopback listener and client.
For a synthetic capture, choose a new directory and run

```sh
go run ./examples/agent/synthetic-capture /path/to/new-capture
go build -o /path/to/suite ./cmd/bedrock-engineering-suite
node sdk/typescript/examples/capture.ts /path/to/suite /path/to/new-capture
```

The TypeScript example requires Node.js 24. Build the SDK package separately
with `npm ci` and `npm run build` in `sdk/typescript` to consume its declarations
and JavaScript from another project. The example uses the checked-in source.
