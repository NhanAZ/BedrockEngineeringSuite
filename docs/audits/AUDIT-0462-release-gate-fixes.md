# AUDIT-0462 — Resolve release validation failures

## Evidence and changes

The v0.11.0 candidate's CI run exposed three failures. The viewer browser
test found a native select in the byte export panel. The existing Radix
select now handles export formats and verified filter suggestions. Browser
tests exercise selection and focus restoration.

The Windows MCP compatibility fixture quit immediately after sending chat.
The test now waits for the server acknowledgement through the existing
packet query before quitting. The macOS build linked Wails code referencing
UTType without its framework. The Darwin cgo file links
UniformTypeIdentifiers for both application and test binaries.

The first macOS retry exposed a cgo preamble error because the Go
explanation was included in the C preamble. The explanation was moved
after the import, leaving only the linker directive in the preamble.

The changes require a new candidate and fresh CI and live validation.
Windows and browser checks run locally. The macOS linker fix requires
verification on the Apple Silicon CI runner.
