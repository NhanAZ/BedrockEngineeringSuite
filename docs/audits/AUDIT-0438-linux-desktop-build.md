# AUDIT-0438 — Linux desktop build target

P3-A02 shares the existing Wails host and React interface across platforms.
Windows-specific console, executable naming and file publication remain in
the Windows adapter. The Linux adapter uses a separate process group and
no-replace file publication. The Ubuntu 24.04 x64 CI job builds the host with
WebKit2GTK 4.1 and packages the GUI, helpers, notices and launcher in a tarball.
The build checks the command form against the built CLI help.

The [platform guide](../desktop-platforms.md) records dependencies and scope.
The Windows desktop build and command tests passed locally. The shared form
changes also passed all seven Chromium workspace tests. A Linux cross-build
without CGO failed because Wails requires its native Linux frontend. This
Windows host has no usable Linux environment. Native compilation and packaging
require the CI runner, and that job has not been observed on GitHub. Native
workflow checks remain in P3-A03 and P3-A04.
