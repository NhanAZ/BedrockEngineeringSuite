# AUDIT-0363 - Check Bedrock profile consistency across interfaces

- Commit subject: `test: cover Bedrock version profile consistency`
- Change type: tests
- Runtime impact: no

## Evidence and scope

The CLI's global selector precedes each command. Loopback tests exercise a pinned proxy session, Golem network session and a separate MCP process, then compare the recorded profile with the bundled profile. Unsupported selections are rejected before starting a session. Desktop tests run the bundled CLI through the same command builder for proxy, Golem network and MCP.

## Validation

The focused loopback and Windows desktop command tests use synthetic servers and temporary captures. Desktop integration runs when `BDP_DESKTOP_BIN` is supplied by the desktop build. The canonical formatter and project quality gate cover the root module. The desktop build checks its separate Go module.

## Follow-up

Public Go API profile conformance remains part of P2-E03. No public server or retail client was used for these tests.
