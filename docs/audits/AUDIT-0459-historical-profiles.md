# AUDIT-0459 — Historical profile runtime builds

## Scope

Restore buildable protocol 2225 runtimes using the suite's pinned historical
gophertunnel copies. The existing signed runtime installer remains the
distribution boundary. The default bundled profile stays on 1.26.71.

The builder uses suite revision b1ae00c for 1.26.60/61, 919edf3 for
1.26.62 and aebfc77 for 1.26.66. The 1.26.60 build changes only the
game-version constant, following the [schema review](../research/protocol-1.26.60-1.26.61.md).
The current world analysis reads block type and pack UUID fields absent from
the older passenger structure. The legacy build omits those fields.

## Validation

The 1.26.61 and 1.26.62 builds compiled and reported protocol 2225.
Dedicated legacy tests passed for both codecs, checking profile resolution
and the network-settings wire round trip. The full
`tools/quality.ps1 -LowMemory` gate passed after correcting a signer lint
finding. Current-protocol tests still run in that gate.

Running the entire current `internal/bedrock` test package with the legacy
codec does not compile because its fixtures reference current-only packets.
The dedicated legacy smoke test is used for these builds. It does not
establish full historical capture or server compatibility.

For live validation, select the matching historical BDS and exercise
authenticated login, resource-pack exchange and spawn. Check negotiated
protocol 2225, bidirectional traffic and capture verification. Preserve
the closed capture and logs if the session fails. Record the exact server
and suite revisions.

## Limits

An attempt to compile the current suite with the historical 2193 codec failed
on missing biome, passenger, transaction and entity definitions. Supporting
that group requires further changes to world analysis and compatibility
tests. No 2193 profile is advertised by the builder.

Historical runtime downloads require a publisher key configured in the
host. Local builds do not publish artifacts or establish a production trust
anchor. Live server login, pack exchange and spawn remain unverified for
the restored profiles.
