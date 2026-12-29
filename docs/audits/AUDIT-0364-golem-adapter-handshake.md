# AUDIT-0364 - Version the Golem adapter handshake

- Commit subject: `feat(golem): version adapter handshake`
- Change type: adapter contract
- Runtime impact: yes

## Intent and evidence

Extend the existing mailbox with a v2 adapter handshake, explicit identities, action capabilities, typed failures and ordered journal metadata. Current clients retain v1 compatibility with older companions. Current companions accept legacy requests. Unknown advertised contracts fail before publishing a request.

The [pinned PocketMine-MP server implementation](https://github.com/pmmp/PocketMine-MP/blob/6a7cc02e9dff59b69241aa0bcffdb9903ce86beb/src/Server.php#L2666-L2692) distinguishes software identity from Minecraft version. The adapter uses the software identity methods. No upstream source was copied.

## Validation

Go mailbox fixtures cover legacy and v2 replies, invalid handshakes, identity mismatches and typed failures. A PHP fixture exercises the companion handshake, response and journal envelope with a synthetic server stub. The canonical quality gate runs these checks.

## Live validation

No server was started for this change. On a disposable PocketMine-MP or Axolotl-PM server, install the rebuilt companion and request capabilities, spawn and reset. Confirm the advertised software version, matching request IDs and ordered journal. Submit an unsupported action and check the typed failure. Retain the journal and server log if the flow fails. P1-B04 covers exact server-version conformance.
