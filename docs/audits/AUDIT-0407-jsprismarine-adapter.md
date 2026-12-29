# AUDIT-0407 - JSPrismarine adapter

Commit subject `feat(golem): add JSPrismarine adapter`.

The [embedding guide](https://github.com/JSPrismarine/JSPrismarine/blob/8a3f7c865075922c866f86df9e781a0fa02e0f3e/docs/guide/extending.md)
documents the Node.js `Server` API and its event subscriptions. The npm
`@jsprismarine/prismarine` 0.30.3 package identifies that revision as its
`gitHead`. The reviewed [server](https://github.com/JSPrismarine/JSPrismarine/blob/8a3f7c865075922c866f86df9e781a0fa02e0f3e/packages/prismarine/src/Server.ts),
[session manager](https://github.com/JSPrismarine/JSPrismarine/blob/8a3f7c865075922c866f86df9e781a0fa02e0f3e/packages/prismarine/src/SessionManager.ts)
and [player session](https://github.com/JSPrismarine/JSPrismarine/blob/8a3f7c865075922c866f86df9e781a0fa02e0f3e/packages/prismarine/src/player/PlayerSession.ts)
provide the supported operations. The relevant API files match the later
source revision previously recorded in the support ledger.

The adapter uses the existing Golem v2 mailbox and operates on existing
players. Spawn and reset are unavailable. Event observations precede final
server handling and retain the phase and current cancellation state.
The shared JavaScript envelope validation is also used by the Pumpkin adapter.

Synthetic action, event, rejection and restart tests passed. The actual
0.30.3 server constructor and mailbox handshake passed on Windows with Node
26.4.0 after a test-only export fallback was applied to the disposable npm
installation. An unmodified import fails because the published protocol
package does not export `CameraAimAssistPacket` and other required paths.
The same initial failure was observed with 0.30.2. No upstream files are
patched by the adapter. The Go Golem client also completed capabilities,
list, subscribe and events against the constructed server. Network login and
live player actions remain untested.

The [usage guide](../../integrations/golemagent-jsprismarine/README.md)
describes the test-only workaround and limitations.
