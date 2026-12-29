# Nukkit PetteriM1 Edition GolemAgent

This plugin provides a local Golem v2 mailbox for [Nukkit PetteriM1 Edition at c8fce87](https://github.com/PetteriM1/NukkitPetteriM1Edition/commit/c8fce8753547291e6084352d12739a0719551b4a). Its [protocol constants](https://github.com/PetteriM1/NukkitPetteriM1Edition/blob/c8fce8753547291e6084352d12739a0719551b4a/src/main/java/cn/nukkit/network/protocol/ProtocolInfo.java) identify Bedrock 1.26.70, protocol 2259. Other revisions are rejected.

## Build and install

Build a clean checkout with Java 17 and Maven. The upstream JAR records an abbreviated revision. The stamping helper checks the clean checkout and the JAR's abbreviated revision, then adds the full revision to a separate copy.

```powershell
# Run Maven from the server checkout.
mvn -DskipTests package
# Run these commands from the suite checkout.
./tools/stamp-golem-nukkit-petteri.ps1 -Checkout C:/build/nukkit -ServerJar C:/build/nukkit/target/Nukkit-PM1E.jar -JdkHome C:/jdk-17 -OutputJar C:/build/Nukkit-PM1E-stamped.jar
./tools/build-golemagent-java.ps1 -Target nukkit-petteri -ServerJar C:/build/Nukkit-PM1E-stamped.jar -JdkHome C:/jdk-17 -OutputJar C:/build/GolemAgentNukkitPetteri.jar
```

Copy the plugin to the disposable server's `plugins` directory. Use `GolemAgentNukkitPetteri/mailbox` under the plugin data directory as `golem --data`. Keep the mailbox private on a filesystem supporting atomic moves and owner-only permissions.

## Supported operations

The adapter shares the [Nukkit action implementation](../golemagent-nukkit/README.md). It advertises `spawn`, `list`, `reset`, `capabilities`, `subscribe`, `events` and the player actions `state`, `position`, `isOnline`, `isAlive`, `teleport`, `chat`, `health` and `quit`. Supported events are `PlayerJoinEvent`, `PlayerQuitEvent`, `PlayerChatEvent` and `PlayerTeleportEvent` in `cn.nukkit.event.player`.

Simulated players have local identities and no network peer. They can affect the world and trigger plugins. Use a disposable server. Network login, rendering, pack downloads, inventory, forms and trusted scripts are outside the supported operations.

## Conformance

```powershell
$env:BDP_GOLEM_TEST_NUKKIT_PETTERI_JAVA = 'C:/jdk-17/bin/java.exe'
$env:BDP_GOLEM_TEST_NUKKIT_PETTERI_SERVER = 'C:/build/Nukkit-PM1E-stamped.jar'
$env:BDP_GOLEM_TEST_NUKKIT_PETTERI_PLUGIN = 'C:/build/GolemAgentNukkitPetteri.jar'
go test -count=1 -run '^TestPinnedNukkitPetteriConformance$' -v ./internal/golem
```

The disposable test exercises actions, event order, malformed and cancelled requests, journal identity and restart. If Java cannot reach Microsoft's discovery services, `BDP_GOLEM_TEST_NUKKIT_PETTERI_CACHE` may point to the directory with Nukkit's public `discovery-cache.json` and `openid-cache.json`. See the [audit](../../docs/audits/AUDIT-0396-nukkit-petteri-adapter.md).
