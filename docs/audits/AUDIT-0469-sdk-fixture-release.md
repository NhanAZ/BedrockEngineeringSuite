# AUDIT-0469 — Stabilize the SDK release check

- Commit subject: `test: handle early closure in SDK network fixture`
- Change type: test reliability
- Base revision: `9a6390e24b91f6145e4b70f47cce305dd979fbc2`
- Runtime impact: none

The Windows compatibility job in [Quality run 52714621104](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52714621104)
timed out in the TypeScript SDK network test. The server fixture could
stop accepting the second connection if the first client closed during
the spawn handshake. The hosted log does not establish the exact cause.

The fixture now handles peer cancellation during the handshake, propagates
other server failures to the test process, and allows a longer bounded
client timeout. The client still checks the spawned session and MCP result.
The release candidate must be rebuilt and validated at its new revision.
