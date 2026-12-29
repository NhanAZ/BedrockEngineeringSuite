# AUDIT-0435 — TypeScript agent SDK

P2-E04 publishes a typed Node.js package for the existing CLI, capture and MCP
contracts. The SDK selects an exact network profile, keeps authentication in
the suite, disables transfer following by default and exposes no packet send
hook. CLI process output and MCP messages are bounded. Cancellation and partial
failures remain visible to the caller. The network CLI gains an opt-in
cached-auth-only flag to prevent an SDK call from starting device login.

The TypeScript compiler checks the public declarations. Synthetic tests build
the suite and exercise CLI capture pagination, MCP contract discovery and
pagination, cancellation of a live wait, and offline loopback network sessions
through both interfaces. No real account or public server was used. The package
was built locally and has not been published to an npm registry.
