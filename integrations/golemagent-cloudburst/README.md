# Cloudburst GolemAgent

The local Golem v2 adapter targets [Cloudburst at 1bc9832](https://github.com/CloudburstMC/Cloudburst/commit/1bc9832ab37c1172a9a4faf25c0cfe4fdd962ed9). Its [default protocol](https://github.com/CloudburstMC/Cloudburst/blob/1bc9832ab37c1172a9a4faf25c0cfe4fdd962ed9/server/src/main/java/org/cloudburstmc/server/network/ProtocolInfo.java) is 2259. The adapter requires a clean, fully stamped server build at that revision and Java 25.

## Build and install

Build `shadowJar` from the pinned server checkout using its Gradle wrapper and Java 25. Initialize its submodules before building. From this checkout, run the following with paths to the resulting JAR and JDK.

```powershell
./tools/build-golemagent-java.ps1 -Target cloudburst -ServerJar C:/build/Cloudburst.jar -JdkHome C:/jdk-25 -OutputJar C:/build/GolemAgentCloudburst.jar
```

Place the plugin JAR in the disposable server's `plugins` directory. The annotation-based plugin creates its private mailbox at `plugins/golem-agent/mailbox`. Pass that directory to `golem --data`. Use a filesystem supporting atomic moves and owner-only permissions.

## Supported operations

The adapter advertises `spawn`, `list`, `reset`, `capabilities`, `subscribe`, `events`, and the player actions `state`, `position`, `isOnline`, `isAlive`, `teleport`, `chat`, `health` and `quit`. Supported events are `PlayerJoinEvent`, `PlayerQuitEvent`, `PlayerChatEvent` and `PlayerTeleportEvent` in `org.cloudburstmc.api.event.player`.

Synthetic players use an in-memory channel and a locally signed identity. They can affect the world and trigger other plugins, so use a disposable server. Network login, rendering, pack downloads and inventory operations are outside this adapter's scope. Spawn may wait up to 20 seconds for initial chunks. The adapter limits a session to 32 simulated players.

## Conformance

```powershell
$env:BDP_GOLEM_TEST_CLOUDBURST_JAVA = 'C:/jdk-25/bin/java.exe'
$env:BDP_GOLEM_TEST_CLOUDBURST_SERVER = 'C:/build/Cloudburst.jar'
$env:BDP_GOLEM_TEST_CLOUDBURST_PLUGIN = 'C:/build/GolemAgentCloudburst.jar'
go test -count=1 -run '^TestPinnedCloudburstConformance$' -v ./internal/golem
```

The test launcher initializes the actual server without binding a network listener and drives its global scheduler. The test covers actions, event order, independent player sessions, malformed and cancelled requests, journal identity and restart. It does not validate a retail client or network login. See [the audit](../../docs/audits/AUDIT-0397-cloudburst-adapter.md).
