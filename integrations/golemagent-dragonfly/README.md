# Dragonfly GolemAgent

This Go package attaches the Golem v2 mailbox to a host-owned Dragonfly world.
It targets [Dragonfly 0c07324](https://github.com/df-mc/dragonfly/commit/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb), an MIT-licensed development revision using [Bedrock protocol 2259](https://github.com/Sandertv/gophertunnel/blob/50defa730ee5f2e77ad2bf3973d3bdc9a3ac05ba/minecraft/protocol/info.go).
The module pins the source revision. When dependency build information is present,
the package rejects a different or replaced Dragonfly module.

## Use

Build the host against the pinned dependency and pass its world to `New`.
Start `Run` in a goroutine with a cancellable context, then wait for it to
return before closing the world. For example, the host can use
`dragonflyagent.New(privateMailboxDirectory, server.World())` and pass that
directory to `golem --data`. The host owns the world and server lifecycle.
Use a dedicated private directory on a local filesystem. A stale `agent.lock`
after a crash must be inspected and removed by the operator only after confirming
that the old host has stopped.

The mailbox grants server authority. Windows restricts its directory ACL to the
current user, and other systems use owner-only directory permissions. Requests,
responses and journals remain on disk for inspection. The journal stops the
agent at 64 MiB, messages are limited to 1 MiB, and the request directory is
limited to 4096 entries. Archive or remove old mailbox artifacts only while the
agent and its clients are stopped.

## Supported behavior

The adapter creates up to 32 player entities using Dragonfly's public world and
player APIs. They have no network session and are outside the server connection
registry. Consequently `isOnline` is false even when the entity is spawned.
The adapter supports state, position, alive status, teleport, chat and quit,
plus capabilities, spawn, list, reset, subscriptions and event retrieval.
Subscriptions cover `PlayerJoin`, `PlayerQuit`, `PlayerChat` and
`PlayerTeleport` for adapter-owned entities. Join is recorded after entity
insertion. Chat uses Dragonfly's global chat writer and may reach host chat
subscribers. Events omit message text. Host code that replaces an
entity's handler can interrupt its event observations.

These actions affect the supplied world and may trigger server behavior. Use a
disposable world. Login, network traffic, rendering and resource packs are not
simulated. No network-client conformance is implied.

## Conformance

From this directory run `go test -count=1 -v ./...` and `go vet ./...`.
The test creates a disposable real Dragonfly world without a network listener,
uses the suite's Golem client, and checks action results, event order, cancellation,
stale boot rejection, cleanup and restart. The repository-local test dependency
uses the root module replacement in `go.mod`.
See [the audit](../../docs/audits/AUDIT-0404-dragonfly-adapter.md).
