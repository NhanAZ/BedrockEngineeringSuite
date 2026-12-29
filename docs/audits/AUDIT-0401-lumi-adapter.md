# AUDIT-0401 - Lumi adapter conformance

Commit subject `feat(golem): add Lumi adapter`.

[Lumi 915d27295eb16793823b7fa36d278fa768b22168](https://github.com/KoshakMineDEV/Lumi/commit/915d27295eb16793823b7fa36d278fa768b22168) is LGPL-3.0. Its [protocol constants](https://github.com/KoshakMineDEV/Lumi/blob/915d27295eb16793823b7fa36d278fa768b22168/src/main/java/cn/nukkit/network/protocol/ProtocolInfo.java) select 2225. The [plugin manager](https://github.com/KoshakMineDEV/Lumi/blob/915d27295eb16793823b7fa36d278fa768b22168/src/main/java/cn/nukkit/plugin/PluginManager.java) uses annotated event-bus listeners. The adapter shares Nukkit actions and the Java mailbox, with a Lumi-specific player identity and event registration.

The matching [official release](https://github.com/KoshakMineDEV/Lumi/releases/tag/v1.6.10-915d27295eb16793823b7fa36d278fa768b22168) JAR matched the published digest and embedded full revision. The [disposable conformance test](../../internal/golem/powernukkitx_test.go) passed with Java 21, including actions, events, malformed and cancelled requests, journal identity and restart. The shared legacy event registration also passed the Nukkit PetteriM1 conformance regression.

| Artifact | SHA-256 |
| --- | --- |
| Lumi release JAR | `7aedde0907ea7a14315ab35f70f01be3f6443b4615aa64b1996156748bea88f0` |
| GolemAgentLumi | `e6f2b669621f0d5ffc96c00ab42584e628db8cae8e0e007fcd34715b35276205` |

The first probe exposed event-listener class visibility and an uninitialized synthetic-player protocol. Both were corrected before the passing run. The test disables NetherNet and binds to loopback. Network login, rendering and pack downloads remain untested. See the [build guide](../../integrations/golemagent-lumi/README.md).
