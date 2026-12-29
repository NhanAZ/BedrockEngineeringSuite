# JSPrismarine GolemAgent

This adapter attaches the Golem v2 mailbox to an embedded
[JSPrismarine 0.30.3](https://github.com/JSPrismarine/JSPrismarine/commit/8a3f7c865075922c866f86df9e781a0fa02e0f3e)
server. It uses the documented Node.js embedding API. The host owns the server
and its shutdown. The adapter operates on existing online players.

```js
import { attachGolemAgent } from "./integrations/golemagent-jsprismarine/agent.js";

// Construct the JSPrismarine Server as described in its embedding guide.
const agent = attachGolemAgent(server, "/private/absolute/mailbox");
await server.bootstrap();
// When shutting down, await agent.close() before server.shutdown().
```

Pass the mailbox directory to `golem --data`. Restrict it to the operator and
server account using OS permissions. Unix directories must be owner-only.
On Windows, configure a private inherited ACL. After a crash, remove
`agent.lock` only after confirming the old host has stopped.

The adapter supports capabilities, list, state, position, isOnline, isAlive and
teleport. Teleport uses the session's position API and waits for the call to
complete. Check the resulting position separately. Spawn and reset are
unsupported. Join, quit and chat subscriptions observe the server's
pre-spawn, pre-disconnect and pre-delivery events. Their phase and cancellation
state at observation are recorded. Later listeners can still cancel an event.
Chat text is excluded.

Messages are limited to 1 MiB, journals to 64 MiB, and request directory scans
to 4096 entries. Requests, responses and journals remain on disk. Stop the
adapter and clients before cleaning old artifacts.

## Verification

Run `node --test test/*.test.js` from this directory. Set
`BDP_GOLEM_TEST_JSPRISMARINE_HOST` to a disposable directory with the
0.30.3 server and logger installed to exercise the real server constructor.
The published 0.30.3 protocol package omits exports needed by the server.
The unmodified import fails with `ERR_PACKAGE_PATH_NOT_EXPORTED`.
For the isolated test only, `node test/prepare-pinned-host.mjs HOST` adds a
fallback export to that disposable installation. It must never be applied to a
production host. The adapter does not modify upstream packages.
Install `@jsprismarine/prismarine@0.30.3` and
`@jsprismarine/logger@0.30.3` in the disposable host directory first.

The synthetic test exercises player actions and event handling. The pinned
constructor test does not start a listener or establish network login,
resource-pack or rendering compatibility. See
[the audit](../../docs/audits/AUDIT-0407-jsprismarine-adapter.md).
