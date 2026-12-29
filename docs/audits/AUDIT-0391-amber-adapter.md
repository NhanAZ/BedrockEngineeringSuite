# AUDIT-0391 - Amber adapter conformance

- Commit subject: `feat(golem): add Amber adapter`

AmberPM [df98fda7fd3c0138897dbc5ecfa51bb99abc9bdb](https://github.com/Amber-PM/Amber/commit/df98fda7fd3c0138897dbc5ecfa51bb99abc9bdb) is LGPL-3.0 and reports 1.8.0+dev.9999. Its [locked protocol](https://github.com/Amber-PM/BedrockProtocol/blob/e1a6adf9e6def9c10fc0650cbd72c2de2d7bc9a3/src/ProtocolInfo.php) is 2259. Its [PluginBase](https://github.com/Amber-PM/Amber/blob/df98fda7fd3c0138897dbc5ecfa51bb99abc9bdb/src/plugin/PluginBase.php) supports the PHP companion.

The first disposable run exposed a different broadcaster constructor. Amber's [server factory](https://github.com/Amber-PM/Amber/blob/df98fda7fd3c0138897dbc5ecfa51bb99abc9bdb/src/Server.php#L2173-L2179) accepts the protocol ID, and its [packet encoder](https://github.com/Amber-PM/BedrockProtocol/blob/e1a6adf9e6def9c10fc0650cbd72c2de2d7bc9a3/src/DataPacket.php#L84) requires it. The pinned runtime patch uses the server factory and current protocol when that API exists, preserving the older constructor and encoder for the other tested servers. The companion remains a shared PHP implementation.

Windows PHP 8.4.28, locally built clean pinned server sources with locked dependencies and build stamp 9999. Amber ran with external signaling disabled. Each server passed 74 action and 25 behaviour checks, including restart, permissions, malformed and interrupted requests, script boundaries and journal verification.

| Artifact | SHA-256 |
| --- | --- |
| AmberPM server | `95b6e33446b917039babccce66be3958667b4ee22639fbe8975001d68938b3e0` |
| Golem 0.7.0, compat-3 | `d7f45dc2691edc06532faf40527b43a7ec4dde94870f6f79be0bc5fdbb77d009` |
| GolemAgent 0.2.1 | `5c5ace4964cb775d77056d91b26119d139c9d9266e2dbbadf0011d20866f3b92` |

The clean release packaging workflow rebuilt the same PHAR bytes from the source ZIP. The same PHARs passed independently on [PocketMine-MP and Axolotl-PM](AUDIT-0389-golem-pmmp-conformance.md) at the revisions listed there. These tests exercise server-side simulation. Network login, retail rendering and pack downloads were untested. Server builds and journals remain outside Git.

See the [conformance guide](../golem-adapter.md#conformance-checks) for the opt-in test.
