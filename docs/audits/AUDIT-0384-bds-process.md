# AUDIT-0384 - BDS process lifecycle

- Commit subject: `feat(server): manage BDS test process lifecycle`
- Change type: local process management

The manager validates the instance, checks UDP ports, waits for the BDS
startup message and owns the process through graceful shutdown or bounded
termination. Logs remain local and can be read with a size limit. A lock
prevents concurrent starts of the same instance.

Windows wildcard binding can defer a conflict. The availability probe uses
the documented [exclusive address option](https://learn.microsoft.com/en-us/windows/win32/winsock/so-exclusiveaddruse)
before binding. A port can still be taken between the probe and startup.

Synthetic subprocess tests cover readiness, duplicate starts, shutdown,
startup failure, timeout, forced termination, cancellation and occupied
ports. The opt-in Windows 1.26.71.1 test started the official server, observed
readiness and stopped it. No client session was exercised.
