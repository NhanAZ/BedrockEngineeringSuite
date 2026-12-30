# Bedrock Realm discovery and join feasibility

Reviewed 2026-12-29 for P0-D01. **Realm selection is blocked for the suite.** The source review identifies a plausible account-backed route, but does not establish a supported current service contract or a successful join with the suite. P2-D08 remains conditional on verifying that route.

## Evidence

| Source | Finding |
| --- | --- |
| [Minecraft invitation guide](https://help.minecraft.net/hc/en-us/articles/36776460334477-Accept-a-Minecraft-Bedrock-Edition-Realms-Invitation) | The official client accepts an invitation or link through the Realms UI. This does not document an external discovery API. |
| [Minecraft EULA](https://www.minecraft.net/en-us/eula) | Realms requires a Microsoft account with an Xbox Live profile and compatible accounts, devices, platforms and versions. Access is subject to the service terms and ownership or an invitation. |
| [Xbox service authentication](https://learn.microsoft.com/en-us/gaming/gdk/docs/services/fundamentals/s2s-auth-calls/s2s-calls/live-title-service-calls-xbox-live?view=gdk-2604) | Microsoft documents relying-party-specific XSTS requests for Xbox services. This is general Xbox documentation and does not establish permission to use the Realms endpoint. |
| [Bundled Go Realms client](../../third_party/gophertunnel/minecraft/realms/realms.go) | Uses the legacy Bedrock frontend, `GET /worlds`, `GET /worlds/v1/link/{code}` and `GET /worlds/{id}/join`. It sends `MCPE/UWP`, the compiled game version and an XSTS token for `https://pocket.realms.minecraft.net/`. |
| [Prismarine Realms constants](https://github.com/PrismarineJS/prismarine-realms/blob/fad98435fd834e4d2280ab86a636561630a25f19/src/constants.js), [routes](https://github.com/PrismarineJS/prismarine-realms/blob/fad98435fd834e4d2280ab86a636561630a25f19/src/bedrock/api.js), [client](https://github.com/PrismarineJS/prismarine-realms/blob/fad98435fd834e4d2280ab86a636561630a25f19/src/index.js) | Uses the same paths and audience with a different host, `https://pocket.realms.minecraft.net`. Its [request code](https://github.com/PrismarineJS/prismarine-realms/blob/fad98435fd834e4d2280ab86a636561630a25f19/src/rest.js) sends a version header and can set `is-prerelease` for preview. The invite helper can accept an invitation by default. |
| [Prismarine Bedrock client](https://github.com/PrismarineJS/bedrock-protocol/blob/519e01d6a724dc07539e80104c10108bc45999f5/src/client/auth.js) | Selects a requested Realm ID, obtains the join response and handles `NETHERNET_JSONRPC` through service signaling. A plain host and port assumption is insufficient. |

The Go source selects the Android device configuration by default and requests an XSTS token for the Realms relying party. Its [authentication code](../../third_party/gophertunnel/minecraft/auth/xbox.go) uses the SISU session in go-xsapi [v2.0.3](https://github.com/df-mc/go-xsapi/blob/9796a7dad65cd31a404ce7ca4ef575313b5e2557/xal/sisu/oauth2.go), which requests scope `service::user.auth.xboxlive.com::MBI_SSL`. The suite's [account cache](../../internal/authcache/cache.go) owns the Microsoft OAuth token. No token or account response was requested for this review.

## Route and constraints

The source suggests listing accessible Realms after an explicit operator request, selecting one ID, then requesting its join address. A code lookup can lead to invitation acceptance in some clients, so a future read-only selector must avoid implicit membership changes. The Go client reports 403 as not a member, 404 as not found and retries 503 with a three-second ticker until context cancellation. Its [transport identifiers](../../third_party/gophertunnel/minecraft/realms/network_protocol.go) include `DEFAULT`, `NETHERNET` and `NETHERNET_JSONRPC`.

The current compiled client is 1.26.71, protocol 2259. Version and preview handling must match the selected profile. The existing [experience resolver](../../internal/experience/target.go) handles several transport results for featured experiences, but its service authorization and join route are distinct. It has no Realm selector. A Realm implementation would need explicit transport validation, bounded retries and responses, cancellation, and typed errors for authentication, membership, closed or unavailable worlds and unsupported versions.

The two community implementations agree on the paths and audience, but differ on the host and transport handling. The official sources describe the user workflow and general Xbox authentication. The review found no first-party public contract for these Realms endpoints, their stability or third-party client access. No live account-backed discovery, join or preview session was performed.

## Follow-up

Keep direct and verified experience targets available. Revisit P2-D08 only with a supported service contract and an owner-authorized test of one explicitly selected Realm, including the returned transport and version. Avoid storing account tokens, Realm lists, invite codes or private names in captures and reports.

## Additional review, 2026-12-30

The [pinned CraftBox route](https://github.com/Daniel-Ric/CraftBox/blob/34bf425e72d1118e54ce5be45f3836586427c67e/utils/connectinfo/source_kind.go)
distinguishes default addresses, NetherNet signaling IDs and JSON-RPC messaging
IDs. This is community implementation evidence. It does not establish a
first-party service contract. The [current upstream Go client](https://github.com/Sandertv/gophertunnel/blob/dd47b582c155fb454ce8a747242a71c88b8502a7/minecraft/realms/realms.go)
also differs from the bundled client in version negotiation. The bundled
client reads the compiled protocol version and retries 503 responses until its
context ends. Its response reader has no size limit.

The [synthetic contract test](../../internal/experience/realm_contract_test.go)
exercises the bundled client with a cached synthetic XSTS token and an
in-memory HTTP transport. It checks the selected-ID join path, authorization
header, version header, 403 and 404 mappings, and cancellation after a 503.
It makes no network requests and does not verify a live Realm join.

P2-D08 remains blocked. A production selector would also need bounded response
handling, a supported authentication and version policy, transport validation
and a successful owner-authorized join of one selected Realm. No selector is
enabled on the strength of the synthetic test.
