# AUDIT-0388 - Desktop BDS instance controls

- Commit subject: `feat(desktop): manage BDS test instances`

The desktop opens a trusted local BDS root and uses the shared manager to list
installed builds and instances, create an isolated instance, start or stop an
owned process, and read a log tail limited to 65536 bytes. It refuses to switch
roots while it owns processes and stops its processes on application shutdown.
The desktop remembers the selected root locally. It does not install builds or
stop processes owned by other programs.

Windows backend tests cover root selection, invalid names and shutdown. The
desktop build checks Go tests and analysis, CLI option wiring and the packaged
Windows executable. A browser test exercises build selection, creation, start,
log display and stop against the desktop bridge mock. The earlier MCP audit
records the live official BDS test of the shared manager. Native desktop dialog
interaction and Linux or macOS desktop execution remain untested.
