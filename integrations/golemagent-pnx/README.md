# PowerNukkitX GolemAgent

This Java plugin provides a local Golem v2 mailbox on a disposable PowerNukkitX server. It supports the exact [64b5204 revision](https://github.com/PowerNukkitX/PowerNukkitX/commit/64b5204606ac803d2289c6b04a067c99c2fb0868), API 3.0.8, and Bedrock protocol [2259](https://github.com/PowerNukkitX/PowerNukkitX/blob/64b5204606ac803d2289c6b04a067c99c2fb0868/src/main/java/org/powernukkitx/network/NetworkConstants.java). The plugin rejects other server revisions because player initialization uses revision-specific APIs.

## Build and install

Build the pinned server with Java 25 and its Gradle wrapper using `shadowJar`. The resulting `build/powernukkitx.jar` must contain the clean revision in `git.properties`. The build script compiles against that JAR without bundling server classes.

The build includes the shared Java mailbox under `integrations/golemagent-java`.

```powershell
./tools/build-golemagent-pnx.ps1 -ServerJar C:/build/powernukkitx.jar -JdkHome C:/jdk-25 -OutputJar C:/build/GolemAgentPNX.jar
```

Copy the resulting JAR into the disposable server's `plugins` directory. Start the server and use the `GolemAgentPNX/mailbox` directory inside its plugin data directory as `golem --data`. The mailbox grants administrative authority. Keep it private and on a filesystem supporting atomic moves and owner-only permissions. The plugin refuses to start when it cannot set private permissions.

## Supported operations

The handshake advertises `spawn`, `list`, `reset`, `capabilities`, `subscribe`, `events` and the player actions `state`, `position`, `isOnline`, `isAlive`, `teleport`, `chat`, `health` and `quit`. Use `capabilities` before sending actions. Supported event classes are `PlayerJoinEvent`, `PlayerQuitEvent`, `PlayerChatEvent` and `PlayerTeleportEvent` in `org.powernukkitx.event.player`. Subscriptions observe server events, including events from other players, and record class, tick and cancellation only.

Simulated players enter the server's player lifecycle using a local session with no network peer. They have synthetic identities and do not authenticate a real account. They can affect the world and trigger installed plugins. Run only on a disposable world. Network login, resource packs, rendering, inventory, forms, autonomous behaviour and trusted scripts are outside this adapter's supported operations. The PHP adapter's additional capabilities remain specific to its own servers.

The mailbox retains claimed requests, responses and a boot-specific journal. A request from a previous boot is rejected. The journal has an explicit 64 MiB limit, and messages have a 1 MiB limit. A failed journal write disables the plugin. Events retain a 4,096-entry in-memory window, with the full recorded history in the journal.

## Conformance

```powershell
$env:BDP_GOLEM_TEST_PNX_JAVA = 'C:/jdk-25/bin/java.exe'
$env:BDP_GOLEM_TEST_PNX_SERVER = 'C:/build/powernukkitx.jar'
$env:BDP_GOLEM_TEST_PNX_PLUGIN = 'C:/build/GolemAgentPNX.jar'
go test -count=1 -run '^TestPinnedPowerNukkitXConformance$' -v ./internal/golem
```

The opt-in test creates a disposable loopback server, exercises the advertised actions, cancellation, event order and journal identity, then restarts to check stale requests. See [the adapter contract](../../docs/golem-adapter.md) and [the audit](../../docs/audits/AUDIT-0393-powernukkitx-adapter.md).
