# AUDIT-0397 - Cloudburst adapter

Commit subject `feat(golem): add Cloudburst adapter`.

The [pinned Cloudburst revision](https://github.com/CloudburstMC/Cloudburst/commit/1bc9832ab37c1172a9a4faf25c0cfe4fdd962ed9) is LGPL-3.0-or-later. Its [protocol defaults](https://github.com/CloudburstMC/Cloudburst/blob/1bc9832ab37c1172a9a4faf25c0cfe4fdd962ed9/server/src/main/java/org/cloudburstmc/server/network/ProtocolInfo.java) identify protocol 2259. The [plugin annotation](https://github.com/CloudburstMC/Cloudburst/blob/1bc9832ab37c1172a9a4faf25c0cfe4fdd962ed9/api/src/main/java/org/cloudburstmc/api/plugin/Plugin.java), [player lifecycle](https://github.com/CloudburstMC/Cloudburst/blob/1bc9832ab37c1172a9a4faf25c0cfe4fdd962ed9/server/src/main/java/org/cloudburstmc/server/player/CloudPlayer.java), and [upstream test player](https://github.com/CloudburstMC/Cloudburst/blob/1bc9832ab37c1172a9a4faf25c0cfe4fdd962ed9/server/src/test/java/org/cloudburstmc/server/testutil/TestPlayer.java) informed the independently implemented local simulation.

The adapter checks the clean full revision, uses the shared Java mailbox and runs requests on the server scheduler. Its embedded channel has no network peer. The test-only launcher follows the upstream initialization route without binding a listener. The [conformance test](../../internal/golem/powernukkitx_test.go) passed against the Java 25 `shadowJar`, covering actions, event order, independent sessions, malformed and cancelled requests, journal identity and restart. No retail client, network login, rendering or pack download was tested.

| Artifact | SHA-256 |
| --- | --- |
| Cloudburst server build | `e3cc727109eb6b78ab41aafa8be74f1bdf2bc71596ec03a977f2d728951383fa` |
| GolemAgentCloudburst | `15e2e0795e0bf0758f2f89209955467c8a8481e00e2175a8773bb6933e5cbcc7` |

Two independent plugin builds produced the same hash. See the [build guide](../../integrations/golemagent-cloudburst/README.md).
