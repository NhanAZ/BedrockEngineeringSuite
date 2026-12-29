# AUDIT-0409 - ProxyPass correlation navigation

Commit subject `feat(viewer): navigate explicit ProxyPass correlations`.

The [ProxyPass capture format](https://github.com/CloudburstMC/ProxyPass/blob/d386290c1e1edbce478ddf5f9d6f22b243889980/src/main/java/org/cloudburstmc/proxypass/capture/CaptureFile.java)
records a signed 64-bit reception correlation. The
[session implementation](https://github.com/CloudburstMC/ProxyPass/blob/d386290c1e1edbce478ddf5f9d6f22b243889980/src/main/java/org/cloudburstmc/proxypass/network/bedrock/session/ProxyPlayerSession.java)
allocates it per player session and uses zero when no reception is attached.
The upstream [end-to-end test](https://github.com/CloudburstMC/ProxyPass/blob/d386290c1e1edbce478ddf5f9d6f22b243889980/src/test/java/org/cloudburstmc/proxypass/ProxyEndToEndTest.java)
checks that received and encoded server-bound records share the ID.
No upstream code was copied.

The viewer indexes only imported ProxyPass observations with an explicit
source parent. The key includes source identity, recorded session,
connection, hop and direction. The inspector displays the exact decimal ID
and pages matching records in capture order. Zero and absent observations
never produce links. No timing or adjacency inference is used.

Go tests cover scope, precision, ordering, pagination, zero and malformed
observations. The embedded viewer was rebuilt and the Playwright Chromium
test imported a synthetic ProxyPass file, followed a link in both directions,
and checked for browser errors.
