# AUDIT-0402 - BasaltBE compatibility investigation

Commit subject `docs(golem): record BasaltBE network workflow`.

The [source review](../research/golem-basalt.md) found a supported plugin event API but no public simulated-player registration and removal path. The public player constructor depends on internal network identity and lifecycle state. P2-A04 remains blocked pending a supported lifecycle and P1-B03 conformance.

The pinned Windows release archive matched the published SHA-256. The server was not started because its default implementation binds signaling and discovery to all interfaces. The current literal-address CLI selects RakNet, while this server uses NetherNet. The network workflow is unverified and cannot establish plugin action conformance.

No runtime behavior changed. The project quality gate and `git diff --check` passed for this documentation change.
