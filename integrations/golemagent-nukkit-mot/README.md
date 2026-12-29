# Nukkit-MOT GolemAgent

This plugin provides a local Golem v2 mailbox for [Nukkit-MOT at 9dcdc9a](https://github.com/MemoriesOfTime/Nukkit-MOT/commit/9dcdc9a1aaa8eb4b74a424810ef4c77c85bab7f2). Its [protocol constants](https://github.com/MemoriesOfTime/Nukkit-MOT/blob/9dcdc9a1aaa8eb4b74a424810ef4c77c85bab7f2/src/main/java/cn/nukkit/network/protocol/ProtocolInfo.java) identify Bedrock 1.26.70, protocol 2259. The plugin rejects other revisions.

## Build and install

Build a clean checkout with Java 21 and the upstream Gradle wrapper. The init script adds the full revision and dirty flag to `git.properties`. On Windows, the optional property preserves the original JSON resources when the upstream minifier fails to replace an open file.

```powershell
./gradlew.bat shadowJar --init-script C:/suite/tools/golem-nukkit-mot-git-stamp.init.gradle -PbesSkipResourceMinification
./tools/build-golemagent-java.ps1 -Target nukkit-mot -ServerJar C:/build/Nukkit-MOT-SNAPSHOT.jar -JdkHome C:/jdk-21 -OutputJar C:/build/GolemAgentNukkitMOT.jar
```

Run the first command from the server checkout and the second from the suite checkout. Copy the plugin into the disposable server's `plugins` directory. Use the `GolemAgentNukkitMOT/mailbox` directory under its plugin data directory as `golem --data`. Keep it private on a filesystem supporting atomic moves and owner-only permissions.

## Supported operations

The adapter shares the [Nukkit action implementation](../golemagent-nukkit/README.md), with a separate player lifecycle and revision check. It advertises `spawn`, `list`, `reset`, `capabilities`, `subscribe`, `events`, and the player actions `state`, `position`, `isOnline`, `isAlive`, `teleport`, `chat`, `health` and `quit`. Supported event classes are `PlayerJoinEvent`, `PlayerQuitEvent`, `PlayerChatEvent` and `PlayerTeleportEvent` in `cn.nukkit.event.player`.

Simulated players use local identities and no network peer. They can affect the world and trigger plugins. Use a disposable server. Network login, rendering, pack downloads, inventory, forms and trusted scripts are outside the supported operations.

## Conformance

```powershell
$env:BDP_GOLEM_TEST_NUKKIT_MOT_JAVA = 'C:/jdk-21/bin/java.exe'
$env:BDP_GOLEM_TEST_NUKKIT_MOT_SERVER = 'C:/build/Nukkit-MOT-SNAPSHOT.jar'
$env:BDP_GOLEM_TEST_NUKKIT_MOT_PLUGIN = 'C:/build/GolemAgentNukkitMOT.jar'
go test -count=1 -run '^TestPinnedNukkitMOTConformance$' -v ./internal/golem
```

The disposable loopback test disables NetherNet and metrics, and exercises actions, event order, malformed and cancelled requests, journal identity and restart. The server may download its vanilla palettes on first startup. See the [audit](../../docs/audits/AUDIT-0395-nukkit-mot-adapter.md).
