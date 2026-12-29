# AUDIT-0404 - Dragonfly adapter

Commit subject `feat(golem): add Dragonfly adapter`.

The [pinned Dragonfly source](https://github.com/df-mc/dragonfly/commit/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb)
is MIT licensed and uses [gophertunnel v1.64.0](https://github.com/df-mc/dragonfly/blob/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb/go.mod).
Its [player configuration](https://github.com/df-mc/dragonfly/blob/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb/server/player/conf.go)
and [world transaction API](https://github.com/df-mc/dragonfly/blob/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb/server/world/tx.go)
allow a sessionless player entity to be inserted and removed on the world owner.
The [player handler](https://github.com/df-mc/dragonfly/blob/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb/server/player/handler.go)
provides chat, teleport and quit hooks. Join is observed at insertion by the
adapter. The entities do not represent network connections.

The adapter uses the existing Golem v2 mailbox contract and a dedicated local
Go module. Its conformance test runs a real disposable world and the suite's
client, including typed failures, event ordering, cancelled requests, old boot
rejection and restart. Three consecutive test runs, `go vet` and
`go mod verify` passed on Windows. The test does not start a Bedrock listener
or establish network login, rendering or pack behavior.

The [usage guide](../../integrations/golemagent-dragonfly/README.md) documents
the host lifecycle, permissions, limits and sessionless behavior.
