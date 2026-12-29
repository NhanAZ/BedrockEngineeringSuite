# Golem adapter contract

The server-side adapter is a local development mailbox. Its data directory grants server authority and must remain private. The [Golem guide](golem.md) covers setup and actions. These records describe simulation, not network client traffic.

The [PowerNukkitX](../integrations/golemagent-pnx/README.md) and [Cloudburst Nukkit](../integrations/golemagent-nukkit/README.md) plugins share the Java mailbox. Each plugin validates its own server revision and advertises its own supported operations.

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

## Common action schemas

The [shared JSON Schema](../internal/golem/action-schema.json) has identity
`urn:bedrock-engineering-suite:golem:actions:1`. The companion includes the
same file as `action-schema.json` in its PHAR and reports the identity in the
`capabilities` response. Go callers can use `ActionSchema` and
`ValidateAction` for the common request subset. Adapter-specific requests
remain available through the existing mailbox.

Requests use the existing `op`, `player` and `args` fields. Session actions
omit `player`. Player actions identify an existing simulated player.
Movement coordinates and speed, chat and commands, lifecycle and inventory
operations have explicit argument types. Server-side permissions, item
limits, player state and action outcomes remain authoritative. In particular,
the PHP text limit is measured in bytes and may reject a string accepted by
the JSON Schema character limit.

The attribute, effect and entity-link definitions describe optional read-only
observation projections. The corresponding actions are usable only when
advertised by the adapter. The current PHP companion does not advertise them.
An entity link uses decimal strings for unique IDs to avoid loss of 64-bit
precision. Unknown numeric types remain representable. These projections
are not network packet encodings. The `x-result-schema` annotations describe
the intended result shape where provided.

The existing inventory view is described by the `inventory` and `item`
definitions. Attribute values, effect tick duration and link identity follow
the distinctions in the in-tree gophertunnel
[attribute](../third_party/gophertunnel/minecraft/protocol/attribute.go),
[effect](../third_party/gophertunnel/minecraft/protocol/packet/mob_effect.go)
and [link](../third_party/gophertunnel/minecraft/protocol/entity_link.go)
definitions. This schema describes simulation data and does not assert that
the server exposes every wire field.

## PowerNukkitX adapter

The Go mailbox fixtures exercise handshake negotiation, reply identity,
unsupported operations, deadlines, disconnect and a reply from a restarted
runtime. A disconnect without a reply expires at the caller's deadline.
The PHP fixture exercises the real mailbox dispatch with a synthetic server
stub and checks claimed requests, typed failures and ordered journal rows.
These checks run in `tools/quality.ps1`. They do not establish compatibility
with a running PMMP server. The opt-in server check is described below.

The opt-in `TestPinnedServerConformance` builds its own disposable world and
starts and stops the supplied server twice. Supply a locally built PHAR stamped
with the exact source revision and build number 9999, plus the two plugin
PHARs built by `tools/build-golemagent.ps1`. Verify the checkout revision and
clean source before building. The PHAR stamp is a consistency check, not a
signature or proof of source authenticity.

| Target | Source revision | Server identity | Protocol |
| --- | --- | --- | --- |
| `pmmp` | [6a7cc02](https://github.com/pmmp/PocketMine-MP/commit/6a7cc02e9dff59b69241aa0bcffdb9903ce86beb) | PocketMine-MP 5.44.4+dev.9999 | [1001](https://github.com/pmmp/BedrockProtocol/blob/8eb5a390a8d913ee54b97ac71f42899ecbb5c419/src/ProtocolInfo.php) |
| `amber` | [df98fda](https://github.com/Amber-PM/Amber/commit/df98fda7fd3c0138897dbc5ecfa51bb99abc9bdb) | AmberPM 1.8.0+dev.9999 | [2259](https://github.com/Amber-PM/BedrockProtocol/blob/e1a6adf9e6def9c10fc0650cbd72c2de2d7bc9a3/src/ProtocolInfo.php) |
| `altay` | [c175eb4](https://github.com/altayofficial/Altay/commit/c175eb4672fd23a1fcf5aa54d78ec3529bb9960f) | Altay 5.46.1+dev.9999 | [2259](https://github.com/altayofficial/BedrockProtocol/blob/1ffb7848db0986ccd7ee25fdcd6841cfa551b4e2/src/ProtocolInfo.php) |
| `axolotl` | [31a62bd](https://github.com/axolotl-pm/PocketMine-MP/commit/31a62bd1ae75f2a41dc98f2b18da5fe367bf4f21) | Axolotl-PM 5.53.1+dev.9999 | [2259](https://github.com/axolotl-pm/BedrockProtocol/blob/b524414e244d6e1cf6c5ab3006614fcf8d6d9a28/src/ProtocolInfo.php) |

For each clean pinned checkout, install its locked dependencies with
`composer install --no-dev --classmap-authoritative --no-scripts --ignore-platform-reqs`,
then run `php -d phar.readonly=0 build/server-phar.php --git REVISION --build 9999`
from that checkout. Use PHP with the server's required extensions. Keep the
checkouts, dependencies and built PHARs outside Git. Select one target at a time.

```powershell
$env:BDP_GOLEM_TEST_TARGET = 'pmmp' # or 'axolotl', 'amber' or 'altay'
$env:BDP_GOLEM_TEST_SERVER = 'C:/test-build/PocketMine-MP.phar'
$env:BDP_GOLEM_TEST_PLUGINS = 'C:/test-build/plugins'
go test -count=1 -run '^TestPinnedServerConformance$' -v ./internal/golem
```

The test checks readiness and exact server identity, mailbox permissions,
malformed requests, cancellation, script path restrictions, both action
fixtures, journal ordering and script hashes, and rejection of a previous
boot's request after restart. Windows checks common broad principals for write
access. Review inherited ACLs for other principals before using a real mailbox.
The test uses loopback, disables IPv6 and external signaling, and never
connects a network client. See the [Golem guide](golem.md#validation).
