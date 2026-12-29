# AUDIT-0408 - Serenity adapter

Commit subject `feat(golem): add Serenity adapter`.

The published `@serenityjs/core`, `@serenityjs/plugins` and
`@serenityjs/protocol` 0.8.21 packages identify
[eb6ac97](https://github.com/SerenityJS/serenity/commit/eb6ac9734aeae0d3f4ac441c222804e1af6a6b4d)
as their source revision. The reviewed
[plugin pipeline](https://github.com/SerenityJS/serenity/blob/eb6ac9734aeae0d3f4ac441c222804e1af6a6b4d/packages/plugins/src/pipeline.ts),
[server](https://github.com/SerenityJS/serenity/blob/eb6ac9734aeae0d3f4ac441c222804e1af6a6b4d/packages/core/src/serenity.ts)
and [player](https://github.com/SerenityJS/serenity/blob/eb6ac9734aeae0d3f4ac441c222804e1af6a6b4d/packages/core/src/entity/player/player.ts)
provide plugin lifecycle hooks, player lookup and teleport. The release
protocol is 2193. The later ledger revision has changes to plugin constructor
options and player sound fields, which this adapter does not use.

The adapter uses the shared JavaScript Golem v2 mailbox. It operates on
existing players and records join, leave and chat signals with their observed
phases. The signals do not expose cancellation. No spawn or reset operation
is offered. Host classes are injected so the plugin uses the same package
instances as the server.

Synthetic tests passed for actions, rejections, events, journal ordering and
restart. On Windows with Node 26.4.0, the pinned npm packages loaded the
adapter through the actual plugin pipeline, bound a synthetic join signal,
and shut down cleanly without a network listener. No live player or current
client connection was tested. The shared mailbox refactor also passed the
JSPrismarine synthetic contract tests.

The [usage guide](../../integrations/golemagent-serenity/README.md) records
installation, permissions and limitations.
