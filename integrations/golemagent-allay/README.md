# Allay GolemAgent

The local Golem v2 adapter targets [Allay at 5474493](https://github.com/AllayMC/Allay/commit/54744934c6be419cdb379778ad7fd231ef9a0f2d). This development build is 0.16.1-dev, with API 0.32.0-dev and [protocols through 2225](https://github.com/AllayMC/Allay/blob/54744934c6be419cdb379778ad7fd231ef9a0f2d/server/src/main/java/org/allaymc/server/network/ProtocolInfo.java). Other server revisions are rejected.

## Build and install

Build the pinned clean checkout with Java 21 and its Gradle wrapper using `:server:shadowJar`. From the suite checkout, run the following with paths to the resulting shaded JAR and JDK.

```powershell
./tools/build-golemagent-java.ps1 -Target allay -ServerJar C:/build/allay-shaded.jar -JdkHome C:/jdk-21 -OutputJar C:/build/GolemAgentAllay.jar
```

Place the plugin JAR in the disposable server's `plugins` directory. The private mailbox is `plugins/GolemAgentAllay/mailbox`. Pass it to `golem --data` on a filesystem supporting atomic moves and owner-only permissions.

## Supported operations

Allay supports player entities without a client controller. This adapter creates those entities through the dimension entity manager. It advertises `spawn`, `list`, `reset`, `capabilities`, `subscribe`, `events`, `state`, `position`, `isAlive`, `teleport`, `health` and `quit`. The available events are `EntitySpawnEvent`, `EntityDespawnEvent` and `EntityTeleportEvent` in `org.allaymc.api.eventbus.event.entity`, scoped to the adapter's entities.

State reports `spawned` and `online` separately. These entities have no client controller, so `online` is false. Chat, login, rendering and resource-pack downloads are unsupported. Dimension operations have a ten-second wait limit and the adapter allows up to 32 entities. Use a disposable server because entities can affect the world and trigger plugins.

## Conformance

```powershell
$env:BDP_GOLEM_TEST_ALLAY_JAVA = 'C:/jdk-21/bin/java.exe'
$env:BDP_GOLEM_TEST_ALLAY_SERVER = 'C:/build/allay-shaded.jar'
$env:BDP_GOLEM_TEST_ALLAY_PLUGIN = 'C:/build/GolemAgentAllay.jar'
go test -count=1 -run '^TestPinnedAllayConformance$' -v ./internal/golem
```

The test binds RakNet to loopback, disables NetherNet and metrics, and stops the server through its lifecycle API. It checks entity actions, event order, unsupported chat, malformed and cancelled requests, journal identity and restart. See [the audit](../../docs/audits/AUDIT-0398-allay-adapter.md).
