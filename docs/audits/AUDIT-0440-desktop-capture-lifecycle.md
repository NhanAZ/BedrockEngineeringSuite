# AUDIT-0440 — Desktop capture lifecycle smoke

P3-A04 adds a shared smoke test using the packaged CLI through the desktop
bridge. It starts a loopback proxy with synthetic settings, opens its live
capture, stops it, reopens the closed capture, checks JSON diagnostics and
exports a nonempty capture archive. The test uses no public server or account.

The Linux build script now supplies the packaged executable directory before
running Go tests. Windows runs the same smoke in a detached test process to
protect the invoking console. Native Linux execution remains dependent on the
Ubuntu CI job. The Windows desktop build, shared smoke test and project quality gate passed locally.
