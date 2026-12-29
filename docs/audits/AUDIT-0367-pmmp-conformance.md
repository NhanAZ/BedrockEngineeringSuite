# AUDIT-0367 - Pin PMMP adapter compatibility

- Commit subject: `test(golem): pin PMMP adapter compatibility`
- Change type: opt-in integration test and documentation
- Runtime impact: none

## Tested environment

The disposable server used [PocketMine-MP 5.44.3](https://github.com/pmmp/PocketMine-MP/releases/tag/5.44.3)
at [51c8777b46683d24cfd29fe650205c22c262b678](https://github.com/pmmp/PocketMine-MP/blob/51c8777b46683d24cfd29fe650205c22c262b678/src/Server.php).
The official release PHAR SHA-256 was
`d8b4d87a64124d83659f629c87d6a8e0e142192f6c719fe4684272ff44105539`.
The server reported Bedrock 1.26.30 and ran with PHP 8.4.28. It listened on
loopback with IPv6 and Xbox authentication disabled for local simulation.

The Golem 0.7.0 runtime PHAR SHA-256 was
`a4fd7a30aac06221a35cc9301d5b124ebc4fafa4ef7bd9e70fdc47c89c65d209`.
The companion checked its runtime source against the in-tree lock at startup.
The rebuilt GolemAgent PHAR SHA-256 was
`a59674125640a9451aebb099915fc2af03c8073ad68420e43c3b61e3f64d580c`.
The runtime under test came from suite revision
`4d59946`. This change adds tests and documentation only.

## Results

The pinned conformance test passed on the running server. It checked the
handshake, capability schema, player lifecycle, chat, inventory, state,
movement, unsupported actions and invalid arguments. The existing development
server integration test also passed its 74 smoke checks, 25 behaviour checks
and timeout isolation check. The server was stopped after testing.

The server-side simulation has no real network login, client rendering or
resource-pack validation. Logs and journals remain in the task's temporary
directory. The ordinary quality gate skips live server tests unless explicitly
enabled.
