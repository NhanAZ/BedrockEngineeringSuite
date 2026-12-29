# Serenity GolemAgent

This plugin connects the Golem v2 mailbox to
[Serenity 0.8.21](https://www.npmjs.com/package/@serenityjs/core/v/0.8.21).
The host must install matching `@serenityjs/core`, `@serenityjs/plugins` and
`@serenityjs/protocol` packages. Node 26.4.0 was used for verification.

Create a directory under the host's plugins directory with a
`package.json` containing `{"name":"golem-agent","main":"index.cjs"}`.
In `index.cjs`, use the host's own packages and replace the two absolute paths
with the installed adapter path and a private mailbox directory.

```js
const { Plugin } = require("@serenityjs/plugins");
const { Vector3f } = require("@serenityjs/protocol");
const { version: coreVersion } = require("@serenityjs/core/package.json");
const { createGolemAgentPlugin } = require("C:/path/to/integrations/golemagent-serenity/plugin.mjs");
exports.default = createGolemAgentPlugin({
  Plugin, Vector3f, coreVersion, directory: "C:/private/golem-mailbox",
});
```

Pass the mailbox directory to `golem --data`. Restrict access to the operator
and server account using OS permissions. Unix directories must be owner-only.
On Windows, configure a private inherited ACL. After a crash, remove
`agent.lock` only after confirming the old host has stopped.

The plugin supports capabilities, list, state, position, isOnline, isAlive and
teleport for existing players. Spawn and reset are unsupported. Join, quit
and chat subscriptions record the observed server event phase. The join event
occurs during login, and chat is observed before delivery. The signals do not
expose cancellation. Chat text is excluded.

Messages are limited to 1 MiB, journals to 64 MiB, and request directory scans
to 4096 entries. Requests, responses and journals remain on disk. Stop the
adapter and clients before cleaning old artifacts.

## Verification

Run `node --test test/*.test.js` from this directory. Set
`BDP_GOLEM_TEST_SERENITY_HOST` to a disposable directory containing the three
pinned packages to exercise the real plugin pipeline. The test constructs the
server without opening a network listener. Synthetic tests cover actions,
rejections, events and restart. The pinned release uses protocol 2193, so
current-client login and live player behavior remain unverified.
See [the audit](../../docs/audits/AUDIT-0408-serenity-adapter.md).
