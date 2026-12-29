# Bedrock Engineering Suite TypeScript SDK

The SDK targets Node.js 24 or newer and the suite's v1 CLI and MCP contracts.
It has no runtime dependencies. Build from this checkout with `npm ci` and
`npm run build` in this directory. `npm pack` builds the distributable package.
The host selects a trusted suite executable and owns its account configuration.

```ts
import { SuiteClient } from '@nhanaz/bedrock-engineering-suite-sdk';

const suite = new SuiteClient('/path/to/bedrock-engineering-suite');
const signal = AbortSignal.timeout(30_000);
const summary = await suite.analyze('/path/to/closed-capture', signal);
for await (const event of suite.inspect('/path/to/closed-capture', { limit: 50, signal })) {
  console.log(event.sequence, event.kind);
}
```

`captureMcp` starts a read-only capture MCP process. Call `packetInfo`,
`packetFind`, `packetWait`, `packetGet` or iterate `packets`. Continue using
the returned cursor and the same filter. `networkMcp` and `network` require an
exact profile ID, an explicit authentication mode and a server. Transfers are
off by default. Device mode uses the suite's configured cached account and
never starts interactive login. Run the suite's login command separately.
The CLI scenario can perform the documented Golem operations, which may affect
the connected server. The SDK does not expose arbitrary packet sends.

```ts
const mcp = await suite.captureMcp('/path/to/closed-capture');
try {
  for await (const row of mcp.packets({ limit: 25 }, signal)) console.log(row.sequence);
} finally {
  await mcp.close();
}
```

Pass an `AbortSignal` to cancel a call. CLI cancellation terminates the child
and may leave an incomplete capture or an action already applied. MCP request
cancellation is cooperative. Close MCP sessions and await closure to release
their processes. `SuiteError` retains exit code, diagnostics and available
partial results. These and capture observations may contain private data.
The CLI output limit is 32 MiB and MCP messages are limited to 2 MiB.
See [agent contracts](../../docs/agent-api.md) and [MCP](../../docs/golem-mcp.md).
