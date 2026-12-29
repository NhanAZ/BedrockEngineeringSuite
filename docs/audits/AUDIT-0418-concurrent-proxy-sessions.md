# AUDIT-0418 — Isolated concurrent proxy sessions

P2-B10 keeps the default single-client path. The opt-in
`--max-clients` mode accepts up to 16 physical clients and runs the existing
proxy lifecycle independently for each. Each worker owns its connection
context, upstream dial and pack cache, hop state, observer and live reporter.
The configured upstream account remains shared and token refresh is serialized.
The destination may reject simultaneous use of the same account.

The shared listener assigns session IDs before the Minecraft login. Connection
IDs include the session ID in concurrent mode. With transfer following enabled,
each worker owns an ephemeral RakNet listener and advertises its reachable
address for reconnects. The listener accepts one reconnect per announced
transfer, and the login identity must match the original client. This requires
reachable UDP ports in the local firewall. The shared listener's pre-login
socket observations retain the listener identity. Capacity rejections are
recorded explicitly. Captures retain all sessions in their original event order.

Synthetic loopback coverage exercises simultaneous login and spawn, malformed
input, a transfer, a mismatched reconnect identity, another client's continued
traffic and cancellation. The focused test passed repeated runs and the Go
race detector. A Chromium test applied a session filter from the event
inspector and checked the console. The project quality gate covers the
remaining automated checks. Public-server multi-login behavior and retail
client reconnects remain unverified.

The live check is to connect two authorized clients to a controlled Bedrock
server, exercise a `Transfer` on one client, and confirm that the other
continues exchanging packets. Inspect the capture for distinct session IDs,
hop IDs, pack exchanges and the transfer rewrite if the flow fails.
