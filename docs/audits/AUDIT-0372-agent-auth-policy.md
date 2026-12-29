# AUDIT-0372 - Agent authentication policy parity

- Commit subject: `test(auth): cover CLI Golem and MCP policy parity`
- Change type: tests and documentation
- Runtime impact: no

## Evidence

The proxy CLI and Golem network CLI use the shared session authentication
configuration with device login permitted. MCP uses the same configuration
with cached-only authentication and can retry after an external login.
The test runs terminal entry points in subprocesses with piped input and
calls the MCP tool over its line transport.

Synthetic cases cover an unconfigured account, a selected account with no
cache, an expired local age, a malformed cache and a fresh cache. A second
account verifies selection. The empty experience selector stops resolution
before any token request. The test checks that MCP returns an actionable
error without exposing account labels or token contents.

## Validation

The focused parity test passed. Existing auth-cache tests cover refresh
failure without device fallback in cached-only mode. The project quality
gate covers tests, static analysis and builds. No Microsoft login or
public server was used.
