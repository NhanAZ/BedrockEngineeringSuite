# AUDIT-0441 — macOS desktop build

P3-A05 adds an Apple Silicon CI job and an application bundle with native
helpers, notices and a validation report script. The script signs each
executable, signs the bundle, verifies the signature and checks the ZIP.
CI uses ad hoc signing. Developer ID signing and notarization require
separate credentials and distribution verification.

Apple recommends placing scripts in Resources. The CLI resolves the report
script there when running from a macOS app bundle and retains the existing
working-directory lookup elsewhere. A focused test covers both layouts.

Native macOS compilation, signing and execution require the macOS runner.
The Darwin arm64 CLI and adapter cross-compiled with CGO disabled. The PowerShell script parsed and the Windows-hosted project quality gate passed. Native Wails compilation and codesign were not executed on this Windows host.
