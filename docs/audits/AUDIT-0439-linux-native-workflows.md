# AUDIT-0439 — Linux native workflows

P3-A03 uses the shared Wails native dialogs and user configuration paths.
The Linux process adapter starts a separate process group and sends SIGINT.
After a 20-second grace period, the desktop terminates an unresponsive
process and records the escalation in its log. A forced stop may leave an
incomplete capture. The default generated capture path works on all targets.

The Linux-only workflow test exercises configuration paths, invalid dialog
requests, synthetic device instructions, interactive input, graceful shutdown,
bounded log preview and no-replace publication. It does not contact Microsoft
or display a native dialog. Native execution requires the Ubuntu CI runner.
The Windows desktop build, its packaged CLI checks, and the project quality gate passed. The Linux workflow test and adapter cross-compiled with a minimal desktop stub. Native Linux execution remains unverified.
