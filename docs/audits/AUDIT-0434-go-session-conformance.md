# AUDIT-0434 — Public Go session conformance

P2-E03 exercises the public client and listener APIs against disposable offline
loopback servers. Tests check exact profile selection, unsupported profiles,
cancelled and timed-out connection attempts, login and spawn, transfer to a
second listener, and clean disconnect. Synthetic unknown IDs and malformed
Text payloads are verified through raw observation before decoding. These
fixtures never contact a public server or use account material.

The runnable [loopback example](../../examples/go-session/main.go) is also
exercised by a Go test. The test validates the local protocol flow. Real client
rendering and authenticated public-server behavior remain untested here.
