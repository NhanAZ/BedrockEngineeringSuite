# AUDIT-0466 — Coordinate network fixture shutdown

- Commit subject: `fix(ci): synchronize network fixture shutdown`
- Change type: test reliability and roadmap evidence
- Base revision: `babb54b0c2133bd2fed327310d43d86f5bf6293e`
- Runtime impact: none

## Hosted evidence

The [Golem CI run](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52708022284)
passed all required hosted jobs, including the standalone consumer. The
authorized BDS job was skipped. Downloaded reports match the base revision
and include successful capture verification.

The deliberate [assertion](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52708089081),
[startup](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52708093635)
and [timeout](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52708098186)
runs failed the intended PocketMine step. Their downloaded reports contained
the expected failure status and suite revision.

The [Quality run](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52708022223)
failed the transfer fixture under race detection and the session lifetime
fixture on Windows. Both could close while the server was completing a
handshake or flush. The test changes coordinate the lifetime and accept only
expected cancellation on the transfer flush. See FIX-0206.

## Validation

Both affected tests passed 50 consecutive local runs. Local Windows Go lacked
the C compiler needed for race detection, so the hosted race gate remains
the authority for that check. The project quality gate and formatting are run
before committing. Verify the next hosted Quality and Golem CI runs.

The opt-in BDS check was exercised locally as recorded in
[AUDIT-0463](AUDIT-0463-golem-ci.md). It requires an authorized account and
server. Loopback checks do not establish retail-client compatibility.
