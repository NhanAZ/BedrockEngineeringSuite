# AUDIT-0396 - Nukkit PetteriM1 Edition adapter

Commit subject `feat(golem): add Nukkit PetteriM1 Edition adapter`.

The [pinned Nukkit PetteriM1 Edition revision](https://github.com/PetteriM1/NukkitPetteriM1Edition/commit/c8fce8753547291e6084352d12739a0719551b4a) uses [GPL-3.0](https://github.com/PetteriM1/NukkitPetteriM1Edition/blob/c8fce8753547291e6084352d12739a0719551b4a/LICENSE). Its [protocol constants](https://github.com/PetteriM1/NukkitPetteriM1Edition/blob/c8fce8753547291e6084352d12739a0719551b4a/src/main/java/cn/nukkit/network/protocol/ProtocolInfo.java) identify 2259 and 1.26.70. [PluginBase](https://github.com/PetteriM1/NukkitPetteriM1Edition/blob/c8fce8753547291e6084352d12739a0719551b4a/src/main/java/cn/nukkit/plugin/PluginBase.java) and the [player lifecycle](https://github.com/PetteriM1/NukkitPetteriM1Edition/blob/c8fce8753547291e6084352d12739a0719551b4a/src/main/java/cn/nukkit/Player.java) provide the integration surface.

The adapter uses the Nukkit action and synthetic-player implementations. The [stamping helper](../../tools/stamp-golem-nukkit-petteri.ps1) checks the clean checkout and the JAR's abbreviated revision before adding a full revision and dirty flag to a copy. The upstream Maven build records an abbreviated revision. The plugin checks the full stamp at startup.

The Java 17 Maven build passed the [disposable conformance test](../../internal/golem/powernukkitx_test.go), including actions, events, malformed and cancelled requests, journal identity and restart. The test used the server's public metadata cache fallback when Java could not reach Microsoft's HTTPS endpoints. Real client login, rendering and resource-pack downloads were untested.

| Artifact | SHA-256 |
| --- | --- |
| Stamped server build | `5e0388de67fba6f807910f8820c4e50de8664c734a5477b5a8aed1175aa0568a` |
| GolemAgentNukkitPetteri | `cef209a528eb06bdaa4c90c9b0af6cbd6149e4a54f7f619eedf93dc4f083d871` |

See the [build guide](../../integrations/golemagent-nukkit-petteri/README.md).
