# AUDIT-0394 - Cloudburst Nukkit adapter

Commit subject `feat(golem): add Cloudburst Nukkit adapter`.

The [pinned Cloudburst Nukkit revision](https://github.com/CloudburstMC/Nukkit/commit/b8ab2390cd3864957acabdadbe5894ca76d25290) uses [GPL-3.0](https://github.com/CloudburstMC/Nukkit/blob/b8ab2390cd3864957acabdadbe5894ca76d25290/LICENSE). Its [protocol constants](https://github.com/CloudburstMC/Nukkit/blob/b8ab2390cd3864957acabdadbe5894ca76d25290/src/main/java/cn/nukkit/network/protocol/ProtocolInfo.java) identify 2259 and 1.26.70. [PluginBase](https://github.com/CloudburstMC/Nukkit/blob/b8ab2390cd3864957acabdadbe5894ca76d25290/src/main/java/cn/nukkit/plugin/PluginBase.java) and the [player lifecycle](https://github.com/CloudburstMC/Nukkit/blob/b8ab2390cd3864957acabdadbe5894ca76d25290/src/main/java/cn/nukkit/Player.java) provide the integration surface.

The independently implemented plugin creates a local player and invokes the native login and spawn lifecycle. It initializes the pinned private login-data field with synthetic server-local data. The plugin rejects other revisions and advertises only its implemented actions. The shared Java mailbox was extracted from the existing PowerNukkitX adapter and is compiled into each plugin without server classes. Both adapters passed their own disposable-server conformance tests after the extraction.

The [Cloudburst conformance test](../../internal/golem/powernukkitx_test.go) passed with Java 17 on Windows. It covered actions, event order, invalid and cancelled requests, malformed input, journal identity and restart. Nukkit's HTTPS metadata requests timed out in Java on this host, so the test used its cache fallback with metadata fetched from the official HTTPS endpoints. No authentication checks were disabled. A second plugin build produced identical bytes.

| Artifact | SHA-256 |
| --- | --- |
| Server build | `fb6fe688d285dddc342cc2d62ab3ad6c114ea7eb6728472c40ca91018fbdf6f5` |
| GolemAgentNukkit | `8fb5abeceb5cf81b33e7a15e71c01956428cf4e11960383ad99b2f23c2786b41` |
| PowerNukkitX shared-mailbox regression build | `f0c32662809f8cd80f854502b599f01ec6b7dafbd8927de664d104317175a2d3` |

The tests cover server-local simulation. Real client login, rendering and resource-pack downloads were untested. See the [build guide](../../integrations/golemagent-nukkit/README.md).
