# PumpkinMC GolemAgent

This WebAssembly plugin attaches the Golem v2 mailbox to the
[PumpkinMC 0.3.1+26.4.1-26.70 release](https://github.com/Pumpkin-MC/Pumpkin/releases/tag/0.3.1%2B26.4.1-26.70).
The plugin checks the server version before opening its mailbox. Pumpkin's
public API does not implement simulated-player spawning at this revision.
The adapter operates on existing online players only.

## Build and install

With Node.js and npm, run `npm ci`, `npm test`, and `npm run build` in
this directory. Copy `build/GolemAgentPumpkin.wasm` to the disposable
server's `plugins/GolemAgent.wasm`. The build uses pinned npm dependencies
and the included WASI interface definitions.

In the server's `pumpkin.toml`, explicitly grant the plugin its data
permissions before starting the server.

```toml
[plugins.overrides.GolemAgent]
allowed_permissions = ["fs.read.data", "fs.write.data"]
```

The mailbox is `plugins/data/GolemAgent/mailbox` relative to the server
directory. Pass its absolute path to `golem --data`. Restrict the server
directory and mailbox to the trusted operator and server account using OS
permissions. The plugin inherits those permissions and cannot set Windows ACLs.
Mailbox access grants authority over online players. After a crash, remove
`agent.lock` only after confirming the previous server has stopped.

## Behavior

The adapter supports capabilities, list, state, position, isOnline, isAlive,
and teleport for existing online players. It also supports subscriptions and
events for player join, leave, chat and teleport. Chat text is excluded.
Events are observed at the lowest handler priority and may precede later
handler cancellation. A successful teleport response means the API call
completed. Inspect the resulting position or event to confirm the outcome.
Spawn, reset, chat injection and other player mutations are unsupported.

Messages are limited to 1 MiB, each journal to 64 MiB, and directory scans
to 4096 entries. Requests, responses and journals remain on disk for
inspection. Stop the server and clients before cleaning old artifacts.

## Verification

`npm test` exercises the action and envelope contract with synthetic players.
The opt-in `TestPinnedPumpkinConformance` test in `internal/golem` starts the
verified Windows x64 release on loopback with authentication, telemetry and
updates disabled. Set `BDP_GOLEM_TEST_PUMPKIN_SERVER` and
`BDP_GOLEM_TEST_PUMPKIN_PLUGIN` to the absolute paths of the release binary
and built plugin, then run
`go test -count=1 -run '^TestPinnedPumpkinConformance$' -v ./internal/golem`
from the suite root. It checks the real plugin handshake, mailbox, rejection,
journal, shutdown and restart. It does not connect a player or validate
network login, player actions, resource packs or rendering.

See [the audit](../../docs/audits/AUDIT-0405-pumpkin-adapter.md).
