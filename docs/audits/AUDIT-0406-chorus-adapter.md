# AUDIT-0406 - Chorus adapter

Commit subject `feat(golem): add Chorus adapter`.

The [pinned Chorus revision](https://github.com/bedrock-crustaceans/chorus/commit/97b309963b2723fac9eb5fd634a595b59a47d4c1)
is Apache-2.0. Its [Bevy plugin example](https://github.com/bedrock-crustaceans/chorus/blob/97b309963b2723fac9eb5fd634a595b59a47d4c1/examples/minigame.rs)
demonstrates host plugin registration and entity teleport commands. The
[player collection](https://github.com/bedrock-crustaceans/chorus/blob/97b309963b2723fac9eb5fd634a595b59a47d4c1/crates/game/src/player/players.rs),
[actor view](https://github.com/bedrock-crustaceans/chorus/blob/97b309963b2723fac9eb5fd634a595b59a47d4c1/crates/game/src/actor/query.rs)
and [connection messages](https://github.com/bedrock-crustaceans/chorus/blob/97b309963b2723fac9eb5fd634a595b59a47d4c1/crates/game/src/network/handler/play.rs)
provide the supported player observations and actions. Chat observations omit
message text.

The adapter is a host-owned Rust plugin. It acts on existing player entities
and does not create network sessions or simulated players. Its event journal
records the order of observation across separate Bevy message streams.
Filesystem permissions on Windows remain the operator's responsibility.

The pinned dependency graph was checked with Rust 1.101.0 on Windows.
The conformance test uses a disposable Bevy application with synthetic player
entities and the real Chorus APIs. It checks mailbox actions, teleport,
subscriptions, typed failures, cancellation and journal ordering. Network
login, resource packs and rendering are outside this test.

See the [usage guide](../../integrations/golemagent-chorus/README.md) for
installation, limits and reproduction commands.
