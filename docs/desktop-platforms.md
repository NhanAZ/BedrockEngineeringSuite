# Desktop platform support

The desktop uses the shared React interface embedded in a Go/Wails v2 host.
The current released desktop target is Windows x64. Linux and macOS below are
the first targets for the P3 work. They remain unverified until their build and
smoke checks pass.

| Area | Windows x64 | Linux x64 | macOS arm64 |
| --- | --- | --- | --- |
| Status | Existing portable ZIP | Ubuntu 24.04 LTS CI build target | macOS 15 arm64 CI build target |
| Build | Go toolchain in `desktop/go.mod`, Node.js 24, npm, PowerShell 7 | Same Go and Node, C compiler, pkg-config, GTK3 and WebKit2GTK 4.1 development packages, Wails `webkit2_41` tag | Same Go and Node, Xcode command-line tools and macOS SDK, CGO |
| Runtime | Microsoft Edge WebView2 Runtime | GTK3 and WebKit2GTK 4.1 runtime, graphical desktop session | System WebKit and graphical login session |
| Packaging | ZIP with GUI, CLI, archive helper, notices and validation tool | Directory archive (`.tar.gz`) with executables, notices and desktop launcher | `.app` bundle in ZIP with adjacent helpers and notices in the bundle |
| Signing | Git commit signatures and SHA-256 release checksums exist. Authenticode signing requires a separate certificate and verification. | SHA-256 checksums and signed release provenance planned. Distribution package signing depends on the chosen channel. | Developer ID signing, hardened runtime, notarization and ticket verification require an Apple account. No signing identity is supplied. |
| Dialogs | Wails native open, save and directory dialogs | Wails native GTK dialogs, including cancellation and focus return | Wails native dialogs, including cancellation and focus return |
| User data | Go user config directory under `%APPDATA%` | Go user config directory, normally `$XDG_CONFIG_HOME` or `~/.config` | Go user config directory under `~/Library/Application Support` |
| Process lifecycle | Hidden console and Ctrl+C to request capture shutdown | Separate process group and SIGINT for graceful shutdown, with bounded escalation after failure | Separate process group and SIGINT for graceful shutdown, with bounded escalation after failure |
| Authentication | Suite account cache and local login handoff | Same suite account policy and private file permissions | Same suite account policy and private file permissions |

The planned Linux and macOS entries define the initial packaging and testing
scope. Other distributions and architectures remain unverified. Native dialogs,
authentication handoff and shutdown must be exercised on each target. Keep the
GUI and helper versions aligned. A stopped task must have time to finalize its
capture before forced termination. Store account state and captures in the
user's configuration or explicitly selected library, outside the installation.

## Sources

The [desktop module](../desktop/go.mod) pins Wails v2.17.2. The
[Wails v2 installation guide](https://v2.wails.io/docs/gettingstarted/installation/)
documents native prerequisites and the WebKit2GTK 4.1 build tag. The
[Linux distribution guide](https://v2.wails.io/docs/guides/linux-distro-support/)
lists development and runtime packages. Microsoft documents
[WebView2 distribution](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution)
and [SignTool signing](https://learn.microsoft.com/en-us/windows/desktop/SecCrypto/using-signtool-to-sign-a-file).
Apple describes [Developer ID notarization](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution).
Go documents [UserConfigDir](https://pkg.go.dev/os#UserConfigDir).
These sources were reviewed on 2026-12-29. The planned package and lifecycle
choices are project decisions and require platform tests.

## Build the Linux target

On Ubuntu 24.04 x64, install the native development packages listed in the
Linux CI job, Go as specified in `desktop/go.mod`, Node.js 24 and PowerShell 7.
Install the frontend dependencies and run the build from the checkout

```sh
npm ci --prefix internal/viewer/web
pwsh -File tools/build-desktop-linux.ps1
```

The output is a `.tar.gz` bundle and SHA-256 file under `bin/desktop-linux`.
Extract the bundle and run `./launch.sh` from its directory. The target
requires GTK3 and WebKit2GTK 4.1 at runtime. Golem validation reports also
require `pwsh`. This CI build is a development bundle. Native workflow smoke
tests and release signing remain separate work.

## Linux workflow integration

The shared Wails open, save and directory dialogs use the native GTK backend.
User configuration and default capture paths follow Go's per-user configuration
directory. The CLI shares the account store and displays device instructions
in task output. The desktop sends SIGINT to the task process group and allows
20 seconds for capture finalization before terminating an unresponsive
process. A forced stop can leave an incomplete capture. Output previews are
bounded and exports use a no-replace rename in the destination directory.

## Build the macOS target

On Apple Silicon, install Xcode command-line tools, Go as specified in
`desktop/go.mod`, Node.js 24 and PowerShell 7. Run

```sh
npm ci --prefix internal/viewer/web
pwsh -File tools/build-desktop-macos.ps1
```

The script produces an application bundle in a ZIP and a SHA-256 file.
The CLI helpers are in `Contents/MacOS` and the report script and notices
are in `Contents/Resources`. Development builds use ad hoc signing and
verify the bundle with `codesign`. Pass `-SigningIdentity` with an available
Developer ID identity for hardened runtime signing with a timestamp.
Distribution also requires Apple notarization and ticket verification.
No Developer ID credentials or notarization are configured in CI.

The [GitHub runner reference](https://docs.github.com/en/actions/reference/runners/github-hosted-runners)
lists `macos-15` as arm64. Apple documents
[bundle content placement](https://developer.apple.com/documentation/bundleresources/placing-content-in-a-bundle)
and [the notarization workflow](https://developer.apple.com/documentation/security/customizing-the-notarization-workflow).
These sources were reviewed on 2026-12-30.

## macOS workflow integration

The macOS host uses native Wails dialogs and the per-user Application Support
directory. Tasks run in their own process group, receive SIGINT on stop and
have 20 seconds to finalize before an unresponsive process is terminated.
Task output carries the CLI's device sign-in instructions. Finder launches
may omit Homebrew from PATH. When PowerShell is not already on PATH, the host
checks the standard Apple Silicon and Intel Homebrew locations for `pwsh`.
PowerShell remains required for validation report generation.

The Linux and macOS desktop build scripts accept the same
`-ProfilePublisherKey` or `BES_PROFILE_PUBLISHER_KEY` setting as Windows.
The key is embedded in both the desktop host and its bundled CLI. Without a
configured key, only the bundled profile is available.
