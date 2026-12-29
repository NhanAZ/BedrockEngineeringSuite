# AUDIT-0443 — macOS capture lifecycle

P3-A07 extends the shared packaged CLI smoke to import a synthetic packet
source, open its capture in the desktop API, inspect the original bytes,
check analysis and explanation, and export a verified archive. The test
compares the exported manifest with the source and checks the archive schema.
The existing lifecycle smoke also starts and stops the local proxy.

The macOS build script runs these tests against its bundled executables.
The Windows desktop build, shared smoke tests and project quality gate passed. Native macOS execution
and bundle signing remain unverified until the Apple Silicon CI job runs.
