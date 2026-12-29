# Cloudburst Nukkit GolemAgent

This Java plugin provides a local Golem v2 mailbox for the exact [Cloudburst Nukkit revision](https://github.com/CloudburstMC/Nukkit/commit/b8ab2390cd3864957acabdadbe5894ca76d25290). Its [protocol constants](https://github.com/CloudburstMC/Nukkit/blob/b8ab2390cd3864957acabdadbe5894ca76d25290/src/main/java/cn/nukkit/network/protocol/ProtocolInfo.java) identify Bedrock 1.26.70, protocol 2259. Other revisions are rejected.

## Build and install

Build the pinned server with its Gradle wrapper and Java 17 using `shadowJar`. The server JAR must contain a clean `git.properties` stamp. Build the plugin against that JAR without bundling server classes.

```powershell
./tools/build-golemagent-java.ps1 -Target nukkit -ServerJar C:/build/nukkit.jar -JdkHome C:/jdk-17 -OutputJar C:/build/GolemAgentNukkit.jar
```

Copy the JAR into the disposable server's `plugins` directory. Use the `GolemAgentNukkit/mailbox` directory under its plugin data directory as `golem --data`. The mailbox grants server authority and must remain private on a filesystem supporting atomic moves and owner-only permissions.

## Supported operations

The adapter advertises `spawn`, `list`, `reset`, `capabilities`, `subscribe`, `events` and the player actions `state`, `position`, `isOnline`, `isAlive`, `teleport`, `chat`, `health` and `quit`. Supported event classes are `PlayerJoinEvent`, `PlayerQuitEvent`, `PlayerChatEvent` and `PlayerTeleportEvent` in `cn.nukkit.event.player`. Subscriptions record class, tick and cancellation for server events, including events from other players.

The local player uses a synthetic identity and a session without a network peer. It can affect the world and trigger plugins. Use a disposable world. Network login, rendering, pack downloads, inventory, forms and trusted scripts are outside the supported operations. The shared Java mailbox limits messages to 1 MiB, the journal to 64 MiB and the in-memory event window to 4,096 entries. Previous-boot requests are rejected.

## Conformance

```powershell
$env:BDP_GOLEM_TEST_NUKKIT_JAVA = 'C:/jdk-17/bin/java.exe'
$env:BDP_GOLEM_TEST_NUKKIT_SERVER = 'C:/build/nukkit.jar'
$env:BDP_GOLEM_TEST_NUKKIT_PLUGIN = 'C:/build/GolemAgentNukkit.jar'
go test -count=1 -run '^TestPinnedCloudburstNukkitConformance$' -v ./internal/golem
```

The disposable loopback test exercises actions, event order, malformed and cancelled requests, journal identity and restart. Nukkit fetches public Microsoft discovery and OpenID metadata on startup. If Java cannot reach those services, `BDP_GOLEM_TEST_NUKKIT_CACHE` may point to a directory containing Nukkit's `discovery-cache.json` and `openid-cache.json` from a successful server start or the corresponding official HTTPS endpoints. The server still attempts its normal requests and uses its documented cache fallback. See the [audit](../../docs/audits/AUDIT-0394-cloudburst-nukkit-adapter.md) and [adapter contract](../../docs/golem-adapter.md).
