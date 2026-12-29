# AUDIT-0442 — macOS native workflows

P3-A06 uses the native Wails dialogs and Application Support configuration
paths. The Darwin adapter uses process groups, SIGINT and exclusive rename.
The shared task bridge bounds log previews and allows graceful shutdown
before terminating a stuck process. The host checks standard Homebrew
locations for PowerShell when Finder's PATH does not include it.

The Unix workflow test covers per-user paths, synthetic device instructions,
interactive input, graceful and forced shutdown, and no-replace publication.
A macOS-specific test checks PowerShell discovery without changing an
existing PATH. No Microsoft sign-in or native dialog was exercised locally.
Native execution requires the Apple Silicon runner.

The Darwin adapter and workflow tests cross-compiled with a minimal host stub. The Windows desktop build and project quality gate passed.
