# AUDIT-0375 - Tested agent integration examples

- Commit subject: `docs: add tested CLI MCP and SDK examples`
- Change type: examples and tests
- Runtime impact: no

The examples invoke the structured CLI, query the MCP server over stdio
and use the typed Go SDK. The integration test builds the suite, creates
a synthetic capture and runs each example against it.

All three examples passed locally with PowerShell 7 and the Go toolchain.
The test skips the PowerShell subtest when `pwsh` is unavailable.
The project quality gate runs the Go tests. No real capture or account
was used.
