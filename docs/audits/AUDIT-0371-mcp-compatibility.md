# AUDIT-0371 - MCP compatibility window

- Commit subject: `test(mcp): cover versioned agent contracts`
- Change type: tests and documentation
- Runtime impact: no

## Evidence

The compatibility suite negotiates MCP 2024-11-05 and 2025-11-25 using
the SDK over the server's line transport. Both versions query a synthetic
capture, execute a synthetic mailbox request and complete a loopback
network session with a form and chat. The legacy connection omits the
profile ID and the current connection selects the bundled profile.
The capture test checks that missing profile provenance stays absent.

## Validation

The focused compatibility test passed for both negotiated versions in all
three modes. The project quality gate covers formatting, tests, analysis
and builds. No public server or real account was used.
