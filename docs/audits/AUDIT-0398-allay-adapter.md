# AUDIT-0398 - Allay adapter

Commit subject `feat(golem): add Allay adapter`.

The [pinned Allay revision](https://github.com/AllayMC/Allay/commit/54744934c6be419cdb379778ad7fd231ef9a0f2d) is the upstream master HEAD and uses [LGPL-3.0](https://github.com/AllayMC/Allay/blob/54744934c6be419cdb379778ad7fd231ef9a0f2d/LICENSE). The Java 21 build identifies server 0.16.1-dev and API 0.32.0-dev. Its [protocol definitions](https://github.com/AllayMC/Allay/blob/54744934c6be419cdb379778ad7fd231ef9a0f2d/server/src/main/java/org/allaymc/server/network/ProtocolInfo.java) reach protocol 2225.

The [plugin lifecycle](https://github.com/AllayMC/Allay/blob/54744934c6be419cdb379778ad7fd231ef9a0f2d/api/src/main/java/org/allaymc/api/plugin/Plugin.java) and [player entity component](https://github.com/AllayMC/Allay/blob/54744934c6be419cdb379778ad7fd231ef9a0f2d/api/src/main/java/org/allaymc/api/entity/component/EntityPlayerBaseComponent.java) support controller-free player entities. The adapter uses the shared Java mailbox and the [dimension entity manager](https://github.com/AllayMC/Allay/blob/54744934c6be419cdb379778ad7fd231ef9a0f2d/api/src/main/java/org/allaymc/api/world/manager/EntityManager.java). It reports these entities as spawned and offline, with no chat or client login capability.

The [disposable conformance test](../../internal/golem/powernukkitx_test.go) passed against the pinned Gradle 9.9.1 shaded build. It exercised spawning, state, health, movement, event ordering, unsupported chat, malformed and cancelled requests, journal identity and restart. The test uses loopback RakNet with NetherNet and metrics disabled. No retail client, rendering or pack download was tested. Position may change under gravity after teleport.

| Artifact | SHA-256 |
| --- | --- |
| Allay shaded server build | `8403f172387389bcaabf4e538f05d0bbaa8bfa52d3f8a0f740eacb4b5f6b45f9` |
| GolemAgentAllay | `c737c30ad6e116eba5196e12bdd2039baf6e85315ee1d6dba9ae5eecee313d64` |

Two independent plugin builds produced the same hash.

See the [build guide](../../integrations/golemagent-allay/README.md).
