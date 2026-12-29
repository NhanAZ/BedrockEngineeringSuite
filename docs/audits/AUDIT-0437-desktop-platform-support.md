# AUDIT-0437 — Desktop platform support

P3-A01 records the current Windows x64 target and planned Ubuntu 24.04 x64 and
macOS arm64 targets. The matrix covers build dependencies, packaging, signing,
native dialogs, account storage and process shutdown. The existing desktop
host and build script are Windows-specific.

The [platform matrix](../desktop-platforms.md) cites the Wails v2, Microsoft,
Apple and Go documentation reviewed for the requirements. Linux and macOS
builds, signing and native smoke tests remain pending in the following tasks.
No platform implementation or release artifact changed in this commit.
