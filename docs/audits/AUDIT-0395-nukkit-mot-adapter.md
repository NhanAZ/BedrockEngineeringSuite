# AUDIT-0395 - Nukkit-MOT adapter

Commit subject `feat(golem): add Nukkit-MOT adapter`.

The [pinned Nukkit-MOT revision](https://github.com/MemoriesOfTime/Nukkit-MOT/commit/9dcdc9a1aaa8eb4b74a424810ef4c77c85bab7f2) was the default-branch head on 2026-12-29. It uses [LGPL-3.0](https://github.com/MemoriesOfTime/Nukkit-MOT/blob/9dcdc9a1aaa8eb4b74a424810ef4c77c85bab7f2/LICENSE). Its [protocol constants](https://github.com/MemoriesOfTime/Nukkit-MOT/blob/9dcdc9a1aaa8eb4b74a424810ef4c77c85bab7f2/src/main/java/cn/nukkit/network/protocol/ProtocolInfo.java) identify 2259 and 1.26.70. [PluginBase](https://github.com/MemoriesOfTime/Nukkit-MOT/blob/9dcdc9a1aaa8eb4b74a424810ef4c77c85bab7f2/src/main/java/cn/nukkit/plugin/PluginBase.java) and the [player lifecycle](https://github.com/MemoriesOfTime/Nukkit-MOT/blob/9dcdc9a1aaa8eb4b74a424810ef4c77c85bab7f2/src/main/java/cn/nukkit/Player.java) provide the extension surface.

The adapter shares the Nukkit action implementation and Java mailbox. Its separate synthetic player initializes the protected login data and protocol fields and invokes the native login and spawn lifecycle. Each server has its own revision check and independent conformance run. The plugin JAR contains no server classes.

The upstream build normally records an abbreviated revision. The [build init script](../../tools/golem-nukkit-mot-git-stamp.init.gradle) adds the full revision and dirty flag. On Windows, the upstream JSON minifier failed with an access-denied error when replacing files. The opt-in build property skips that minification and preserves the original JSON resources. The resulting Java 21 server passed the [disposable conformance test](../../internal/golem/powernukkitx_test.go), including actions, events, malformed and cancelled requests, journal identity and restart. Cloudburst Nukkit also passed after the shared action extraction. The server downloaded vanilla palettes on first startup.

| Artifact | SHA-256 |
| --- | --- |
| Nukkit-MOT server build | `91042138f3d5ef23817bec7a472ac4363a12006d1d2f4a3fac0eaed81e1bfd7` |
| GolemAgentNukkitMOT | `0afd52b037de65c2c487a01385f4778ddaae6d47f988cc422ae4c7d18f71f88b` |
| Cloudburst Nukkit shared-action regression build | `a9281c5cee3d79a5c3a2080e6dbff972efda8aa0bf2c46c0908d8f6c9f60171d` |

The tests cover server-local simulation. Real client login, rendering and resource-pack downloads were untested. See the [build guide](../../integrations/golemagent-nukkit-mot/README.md).
