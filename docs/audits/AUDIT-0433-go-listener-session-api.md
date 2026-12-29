# AUDIT-0433 — Go listener session API

P2-E02 adds a versioned server listener using the bundled RakNet and Bedrock
implementation. Authentication defaults on. The host owns the game loop,
identity handling, observation storage and any optional Golem agent. Listener
shutdown closes pending and accepted connections and cancels the attachment.
The bounded observation queue reports loss and omitted payloads.

Synthetic loopback tests cover an offline login, identity, packet observation,
world start, cancellation and Golem shutdown and failure. No public server or
authenticated account was used. The project quality gate covers the package
and builds. The [listener guide](../go-listener-api.md) documents the host
ownership and dependency setup.
