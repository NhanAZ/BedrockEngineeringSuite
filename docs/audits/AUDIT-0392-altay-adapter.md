# AUDIT-0392 - Altay adapter conformance

- Commit subject: `feat(golem): add Altay adapter`

[Altay c175eb4672fd23a1fcf5aa54d78ec3529bb9960f](https://github.com/altayofficial/Altay/commit/c175eb4672fd23a1fcf5aa54d78ec3529bb9960f) is LGPL-3.0 and reports 5.46.1+dev.9999. Its [locked BedrockProtocol](https://github.com/altayofficial/BedrockProtocol/blob/1ffb7848db0986ccd7ee25fdcd6841cfa551b4e2/src/ProtocolInfo.php) is 2259. Its [PluginBase](https://github.com/altayofficial/Altay/blob/c175eb4672fd23a1fcf5aa54d78ec3529bb9960f/src/plugin/PluginBase.php) and [single-argument broadcaster](https://github.com/altayofficial/Altay/blob/c175eb4672fd23a1fcf5aa54d78ec3529bb9960f/src/network/mcpe/StandardPacketBroadcaster.php#L39-L41) match the existing shared PHP adapter. No separate runtime patch is needed.

A clean checkout with locked dependencies was built with stamp 9999 and run on Windows with PHP 8.4.28. The independently started Altay server passed 74 action checks and 25 behaviour checks, including restart, mailbox permissions, malformed and interrupted requests, script boundaries and journal integrity. The tested Golem and GolemAgent PHAR hashes match the [Amber audit](AUDIT-0391-amber-adapter.md).

The locally built Altay PHAR SHA-256 was `bce47a7e600d4ec67f15d0dded1a36e403322e0c64e47688ca0e0319df8ac793`. The test covers server-side simulation. Network login, rendering and resource-pack downloads were untested. Server builds and journals remain outside Git.

See the [conformance guide](../golem-adapter.md#conformance-checks) for the opt-in test.
