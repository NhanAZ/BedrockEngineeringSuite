# AUDIT-0432 — Go client session API

P2-E01 exposes an in-process, versioned client session over the existing
Golem network client. It selects an exact bundled profile and accepts a
host-owned token source or explicit offline identity. Context cancellation,
closure, typed errors and bounded observations are public. Raw packet payloads
are opt-in and loss is reported. The adapter can be replaced by the host.

Synthetic tests cover validation, error propagation, cancellation, observation
copying and queue loss. A separate Go module compiled and ran against the
checkout with both in-tree dependency replacements. Without those replacements,
Go ignores the suite's dependency replacements and the upstream APIs do not
provide the patched transport methods. The consumer setup is documented in
[Go client sessions](../go-session-api.md).

The project quality gate and builds validate the repository implementation.
No live Bedrock server or authenticated session was tested for this API change.
