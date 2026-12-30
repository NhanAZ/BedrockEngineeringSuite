# Xbox friend-session target feasibility

Reviewed 2026-12-29 for P0-D02. The general Xbox session-directory flow is documented, but a supported current Bedrock-specific friend-session join from a user-supplied identifier was not verified. P2-D09 remains blocked. Direct targets and independently verified routes remain the supported scope.

## Evidence

| Source | Finding |
| --- | --- |
| [Microsoft session directory overview](https://learn.microsoft.com/en-us/gaming/gdk/docs/services/multiplayer/mpsd/live-mpsd-overview?view=gdk-2604) | MPSD manages session metadata and invite or gamercard activation. The page is an archived Microsoft reference. |
| [Microsoft activity lookup](https://learn.microsoft.com/en-us/gaming/gdk/docs/reference/live/xsapi-c/multiplayer_c/functions/xblmultiplayergetactivitiesforusersasync?view=gdk-2604) | The documented query takes a local Xbox context, a title service configuration ID (SCID) and explicitly selected player XUIDs. The API is deprecated in favor of the properties variant. A XUID identifies a user, not a session. |
| [Microsoft handle lookup](https://learn.microsoft.com/en-us/gaming/gdk/docs/reference/live/xsapi-c/multiplayer_c/functions/xblmultiplayergetsessionbyhandleasync?view=gdk-2604) | A GUID handle can come from an activity result or an invite. The documented read is GET `/handles/{handleId}/session`. The handle is a service-side pointer. |
| [Microsoft handle write](https://learn.microsoft.com/en-us/gaming/gdk/docs/reference/live/xsapi-c/multiplayer_c/functions/xblmultiplayerwritesessionbyhandleasync?view=gdk-2604) | Writing by handle updates session membership. Handles can expire before the session they point to. |
| [go-xsapi activity query](https://github.com/df-mc/go-xsapi/blob/9796a7dad65cd31a404ce7ca4ef575313b5e2557/mpsd/activity.go), [join](https://github.com/df-mc/go-xsapi/blob/9796a7dad65cd31a404ce7ca4ef575313b5e2557/mpsd/join.go), [client](https://github.com/df-mc/go-xsapi/blob/9796a7dad65cd31a404ce7ca4ef575313b5e2557/mpsd/client.go) | The pinned v2.0.3 client posts to `/handles/query` with an SCID and optional XUIDs. Its join uses PUT `/handles/{id}/session`, a real-time subscription and a membership update. Requests include contract version 107. |
| [NetherNet source notes](https://github.com/df-mc/nethernet-spec/blob/6671c663e73f8fb0995e13ec623589174c2fbd34/README.md#xbox-live) | This community description associates a friend's WebRTC network ID with `SupportedConnections` in the session directory and describes separate PlayFab-authenticated signaling. It does not establish current Bedrock session lookup or permission to join. |
| [Prismarine Bedrock authentication](https://github.com/PrismarineJS/bedrock-protocol/blob/519e01d6a724dc07539e80104c10108bc45999f5/src/client/auth.js) | The examined code covers the client's own world session and Realm handling. It does not establish an explicit friend-session selector. |

## Route and limits

The general candidate input is a session handle GUID obtained from an accepted invite or an explicitly selected activity result. A player XUID, handle GUID and NetherNet network ID are distinct identifiers. The generic Xbox route authenticates a local user, queries activity for a specified SCID and XUID when authorized, resolves the handle, and can write membership by handle. The bundled client demonstrates this sequence at the API level. It does not prove that the suite's Minecraft credentials have the required title permissions, that a Minecraft SCID and session schema are supported for this use, or that joining MPSD establishes a usable Bedrock transport.

No friends were enumerated, no authenticated service requests were made and no private responses or tokens were captured. The source review did not verify a current first-party Minecraft contract or an authorized end-to-end join. Do not promise a friend selector until the required input, title authorization, expiry and transport handoff are established. Any future implementation must accept only an explicitly chosen ID, avoid retaining session tokens and handle authorization and expiry errors.

## Additional review, 2026-12-30

The [Xbox handle GET reference](https://docs.xbox.com/reference/live/rest/uri/sessiondirectory/uri-handleshandleidsessionget)
describes reading a session by handle. The [PUT reference](https://docs.xbox.com/reference/live/rest/uri/sessiondirectory/uri-handleshandleidsessionput)
describes a membership update. Neither establishes that the suite's Minecraft
title credentials can perform a current Bedrock join.

The [pinned CraftBox client](https://github.com/Daniel-Ric/CraftBox/blob/34bf425e72d1118e54ce5be45f3836586427c67e/utils/nethernet/p2p/client.go)
joins MPSD and waits for a nonce addressed to the local XUID. Its
[world data](https://github.com/Daniel-Ric/CraftBox/blob/34bf425e72d1118e54ce5be45f3836586427c67e/utils/nethernet/p2p/world.go)
distinguishes numeric signaling IDs from UUID messaging IDs. Its
[login handling](https://github.com/Daniel-Ric/CraftBox/blob/34bf425e72d1118e54ce5be45f3836586427c67e/utils/proxy/session.go)
passes the nonce into client data. This is evidence of that implementation's
design. It does not verify current service permissions or a successful join.

The [synthetic directory test](../../internal/experience/friend_contract_test.go)
checks the bundled client's explicit-XUID query, contract version, forbidden
response and failure to join without RTA. It does not contact Xbox or enumerate
friends. The query input is a user ID and the returned handle is a separate ID.

P2-D09 remains blocked until an authorized Minecraft-specific session can
establish the required permissions, handle expiry, nonce lifecycle and
transport handoff. Any future implementation must avoid logging the nonce or
private session response and must leave membership on cleanup. No selector was
enabled by this review.
