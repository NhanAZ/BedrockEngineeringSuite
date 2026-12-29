# Use separately installed suite runtimes for Bedrock profiles

## Decision

Select an exact game version and resolve it to a compatible, signed suite runtime for the target platform. Each runtime contains its matching protocol, transport and suite behavior. Keep the default runtime bundled with the desktop distribution. Additional runtimes can be installed in versioned locations.

The [runtime experiment](../research/bedrock-runtime-model.md) compares the models with current and older codecs. Separate workers incurred more startup and package size in the probe. The isolation of upstream dependencies and independent rollback justify that cost for the suite's versioned workflow.

## Interface and lifecycle

Resolve the profile before network activity. CLI and desktop should launch the selected suite runtime for a command or session. MCP must bind its tools to that same selection. A future public Go API should expose the selected runtime through a typed, versioned boundary where cross-process access is needed. Do not send each packet through a newly launched process.

Verify publisher signatures and artifact identity before activation. Stage downloads separately, preserve installed versions, and allow explicit rollback to a previously verified version. Define crash-safe activation, platform support and signing-key rotation in the profile implementation. Reject unsupported selections before dialing.

## Consequences

Each supported runtime needs its own build provenance, security updates, release validation and compatibility evidence. Process management and versioned communication require maintenance. The prototype establishes codec and selection feasibility, with full interface and live-server validation still tracked by P1-A, P1-B and P2-E.
