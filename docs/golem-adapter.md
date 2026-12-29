# Golem adapter contract

The server-side adapter is a local development mailbox. Its data directory grants server authority and must remain private. The [Golem guide](golem.md) covers setup and actions. These records describe simulation, not network client traffic.

## Handshake

`ready.json` retains the outer `bedrockdebugproxy.golem.v1` schema and boot and runtime identities. A current companion also advertises an `adapter` object containing the `bedrockdebugproxy.golem.v2` schema, adapter ID and version, server software name and version, and lists of player and session actions. The `events` capability indicates journal support. The server version identifies the server software, not the Bedrock protocol version.

`golem.ReadReady` reads and validates this handshake without submitting an action. A client uses v2 when the adapter is advertised. A legacy companion without the object uses v1. An unknown or incomplete advertised contract is rejected before a request is published. The current companion also accepts v1 requests from older clients.

The [pinned PocketMine-MP server source](https://github.com/pmmp/PocketMine-MP/blob/6a7cc02e9dff59b69241aa0bcffdb9903ce86beb/src/Server.php#L2666-L2692) defines `getName` and `getPocketMineVersion` for software identity. Its `getVersion` returns the Minecraft version. Axolotl-specific behavior requires its own server validation.

## Requests and replies

A v2 request contains `schema`, `adapter_id`, `boot`, `transport_id`, `deadline_unix_ms` and `request`. The transport ID is a fresh UUID. The request contains `op`, caller `id`, optional `player` and optional `args`. The client supplies the transport ID as the caller ID when omitted. The deadline is absolute Unix milliseconds and must be within ten minutes of the server clock. Messages are limited to 1 MiB.

The reply repeats the schema, adapter ID, boot, transport ID and caller ID, and includes `ok` and server `tick`. Success carries `result`. Failure carries a `failure` object with `code` and `message`, and retains the legacy `error` string. Codes include `identity_mismatch`, `unsupported_action`, `invalid_argument`, `resource_limit`, `cancelled`, `deadline_exceeded` and `internal_error`. Clients verify all identities before accepting a reply. Unknown future codes remain visible to callers.

Requests are claimed before execution. A cancelled or interrupted request may already have had effects. The client does not retry automatically. Inspect the retained request, response and journal before deciding whether to submit another action.

## Events

Journal rows retain the v1 outer schema and include `adapter_schema` and `adapter_id` for current companions. Each row carries boot identity, sequence, UTC time, monotonic elapsed nanoseconds as a decimal string, server tick, kind and data. Sequence defines order even when timestamps or ticks coincide. A journal belongs to one boot. Older rows without adapter fields remain readable as v1 records.

Capabilities describe available operations for that running adapter. They do not prove that a particular action succeeded or that another server implementation supports the same action.
