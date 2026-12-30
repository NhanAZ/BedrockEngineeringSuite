# Desktop workflow coverage

This matrix maps the supported executable and agent workflows to the shared
desktop workspace. The [CLI reference](cli.md), [agent formats](agent-cli.md)
and [MCP contract](golem-mcp.md) define their behavior. Platform build and
execution status is recorded in the [platform guide](desktop-platforms.md).

| Workflow | Desktop control | Coverage |
| --- | --- | --- |
| `run`, including packs-only and capture settings | Proxy and Resource packs | Available |
| `login`, `accounts`, `use`, `rename`, `logout` | Accounts and task output | Available |
| `view`, live or closed capture | Packet viewer, embedded or browser | Available |
| Observed terrain in a native capture | Observed world map | Available for the primary client flow |
| `inspect`, filters and world exports | Analysis & export and World export | Available |
| `verify`, `analyze`, `explain`, `export` | Analysis & export, save full output | Available |
| `import` from ProxyPass or BTCP | Import capture | Available |
| [`capture-interface`](passive-capture.md) | CLI | Available with an operator-installed capture backend |
| Pack `fetch` and `archive` | Resource packs | Available |
| `golem` mailbox requests and scenarios | Golem simulation and task input | Available |
| `golem network` scenarios, reports and interactive JSON Lines | Golem network client and task input | Available |
| `golem mcp` capture, server, simulation and BDS modes | MCP form, host configuration and interactive JSON-RPC | Available, including the selected installed profile in copied configuration |
| MCP packet queries, network tools and BDS tools | Send JSON-RPC through task input or use a trusted MCP host | Available through the protocol |
| Managed BDS instances | BDS instances, using an existing trusted build root | Available |
| Exact Bedrock profile selection and runtime management | Settings | Available for workspace tasks and copied MCP configuration |
| `version`, command help | Settings and CLI help | Available |
| Go and TypeScript SDKs | Host application code | Developer libraries, no desktop control required |
| Go listener and session APIs | Host application code | Developer libraries, no desktop control required |

The desktop runs the same bundled executables and preserves their output limits
and authentication rules. A BDS build is installed through the existing
[installation workflow](bds-test-instances.md#installation). MCP does not
initiate interactive sign-in. Select an installed profile before generating host
configuration. The profile option precedes the command in the generated arguments.
