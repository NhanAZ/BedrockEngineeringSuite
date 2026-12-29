# Lumi GolemAgent

This local simulation adapter supports [Lumi at 915d272](https://github.com/KoshakMineDEV/Lumi/commit/915d27295eb16793823b7fa36d278fa768b22168), protocol 2225. Other revisions are rejected.

## Build and install

Use the matching official release JAR or build the clean pinned checkout with Java 21 and Gradle's `shadowJar`. The [stamping helper](../../tools/stamp-golem-lumi.ps1) can add the full revision to a build whose abbreviated revision matches. The official release already contains the full revision.

```powershell
./tools/build-golemagent-java.ps1 -Target lumi -ServerJar C:/build/Lumi.jar -JdkHome C:/jdk-21 -OutputJar C:/build/GolemAgentLumi.jar
```

Copy the plugin into a disposable server's `plugins` directory. Use `GolemAgentLumi/mailbox` under its data directory as `golem --data`. Keep the mailbox private.

The adapter shares the [Nukkit actions](../golemagent-nukkit/README.md) and Java mailbox. It supports `state`, `position`, `isOnline`, `isAlive`, `teleport`, `chat`, `health` and `quit`, plus the session actions `capabilities`, `spawn`, `list`, `reset`, `subscribe` and `events`. Supported events are the Nukkit player join, quit, chat and teleport events. It has no network peer, resource-pack transfer or rendering.

## Conformance

```powershell
$env:BDP_GOLEM_TEST_LUMI_JAVA = 'C:/jdk-21/bin/java.exe'
$env:BDP_GOLEM_TEST_LUMI_SERVER = 'C:/build/Lumi.jar'
$env:BDP_GOLEM_TEST_LUMI_PLUGIN = 'C:/build/GolemAgentLumi.jar'
go test -count=1 -run '^TestPinnedLumiConformance$' -v ./internal/golem
```

The [audit](../../docs/audits/AUDIT-0401-lumi-adapter.md) records the tested artifacts and limitations.
