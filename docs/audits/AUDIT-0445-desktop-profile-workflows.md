# AUDIT-0445 — Desktop Bedrock profiles

P3-A10 shares the packaged CLI profile-selection check across platforms.
A desktop integration test builds a synthetic Go executable with a clean
temporary Git revision, signs a manifest and serves it over loopback TLS.
It installs a profile, rejects a corrupted update, activates and rolls back
verified runtimes, and checks the exact profile argument passed to the CLI.

Linux and macOS build scripts now embed the configured publisher public key
in the host and CLI, matching Windows. The test uses a temporary key and
does not contact a publisher. Native Linux and macOS execution require their
respective CI runners. The Windows desktop build and integration tests and the project quality gate passed.
