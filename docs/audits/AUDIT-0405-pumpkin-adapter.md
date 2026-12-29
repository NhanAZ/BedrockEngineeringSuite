# AUDIT-0405 - PumpkinMC adapter

Commit subject `feat(golem): add PumpkinMC adapter`.

The [Pumpkin release](https://github.com/Pumpkin-MC/Pumpkin/releases/tag/0.3.1%2B26.4.1-26.70)
resolves to [07c5eb1](https://github.com/Pumpkin-MC/Pumpkin/commit/07c5eb107981e8d8128d55bffa96ed9d1b480b6d).
The published Windows x64 executable matched the upstream SHA-256
`092e9b125b565419c14ed9e207eb96dfe73f259f34e47bdca14d68bc29256d26`.
The [WASM host](https://github.com/Pumpkin-MC/Pumpkin/blob/07c5eb107981e8d8128d55bffa96ed9d1b480b6d/crates/pumpkin-wasm-host/src/plugin.rs)
and [game API](https://github.com/Pumpkin-MC/Pumpkin/blob/07c5eb107981e8d8128d55bffa96ed9d1b480b6d/crates/pumpkin-wasm-host/src/gametest.rs)
were reviewed alongside the pinned `@pumpkinmc/pumpkin-api-ts` package.
The public simulated-player operation is unimplemented. This adapter therefore
exposes only existing online players and records supported server events.

The plugin uses the existing Golem v2 mailbox over the server's WASI data
preopen. It requires explicit filesystem grants and operator-managed OS
permissions. It does not implement a network client, simulated spawn or
authentication bypass.

Synthetic JavaScript contract tests and the Windows release conformance test
passed. The latter loaded the built WASM into a disposable loopback server,
used the Go client, checked typed rejections and journal ordering, and verified
cleanup and a new boot identity after restart. No network player was connected.
Player actions and event hooks were tested synthetically, so their live
behavior remains unverified. A direct network probe did not complete ICE and
does not establish login compatibility.

The [usage guide](../../integrations/golemagent-pumpkin/README.md) records
installation, permissions, limitations and reproduction steps.
