# AUDIT-0393 - PowerNukkitX adapter

- Commit subject: `feat(golem): add PowerNukkitX adapter`

The [pinned PowerNukkitX source](https://github.com/PowerNukkitX/PowerNukkitX/commit/64b5204606ac803d2289c6b04a067c99c2fb0868) is LGPL-3.0, API 3.0.8, with [codec 2259](https://github.com/PowerNukkitX/PowerNukkitX/blob/64b5204606ac803d2289c6b04a067c99c2fb0868/src/main/java/org/powernukkitx/network/NetworkConstants.java). Its [PluginBase](https://github.com/PowerNukkitX/PowerNukkitX/blob/64b5204606ac803d2289c6b04a067c99c2fb0868/src/main/java/org/powernukkitx/plugin/PluginBase.java) supports the Java plugin. The [player constructor and lifecycle](https://github.com/PowerNukkitX/PowerNukkitX/blob/64b5204606ac803d2289c6b04a067c99c2fb0868/src/main/java/org/powernukkitx/Player.java) differ from the PHP adapter.

The new plugin uses a server-local session and synthetic identity, then invokes the native player lifecycle. It rejects other revisions. Its mailbox advertises only the implemented actions and four supported event classes. It has no network peer, trusted script execution, rendering or resource-pack validation. The plugin source is independent and the JAR does not bundle server classes.

A clean pinned checkout built with Java 25 and `shadowJar` passed the [disposable conformance test](../../internal/golem/powernukkitx_test.go) on Windows. The test exercised spawn, state, chat, health, teleport, quit, unsupported actions, invalid arguments, cancellation, malformed input, event order, journal sequence and revision, and restart rejection. The test uses loopback and disables external signaling. Two independent plugin builds produced identical JAR bytes before the final tested build.

| Artifact | SHA-256 |
| --- | --- |
| Server build | `b882cac33b0de1245b6f715ccb13b47829214b0dc9241be240c516d87fc19fa6` |
| Tested GolemAgentPNX | `3dce0299dafcb89d30df96ddcc00cc773d2e17fda40333e9f0099c7c58a68744` |

See the [build and conformance guide](../../integrations/golemagent-pnx/README.md). The live test covers server-local simulation. Real client login, gameplay rendering and pack downloads were untested.
