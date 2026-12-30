# AUDIT-0465 — Verify hosted Golem CI

- Commit subject: `fix(ci): stabilize live wait test and verify consumer`
- Change type: test reliability and CI coverage
- Base revision: `6fd222eb985027a58ac9239c55678e6751e34557`
- Runtime impact: none to protocol, capture or application behavior

## Hosted evidence

The [Golem CI run](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52706379195)
passed the PHP, PowerNukkitX and loopback jobs. The authorized BDS job was
skipped as configured. The downloaded reports identify the tested revision and
the canonical and packs-only capture checks passed.

The deliberate [assertion](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52706412712),
[startup](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52706417114)
and [timeout](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52706421440)
runs each failed only the intended PocketMine step. Their downloaded reports
showed `assertion_failed`, `startup_timeout` and `scenario_timeout`.
The probe reports originally lacked the suite revision, so their provenance
was checked against the GitHub run SHA. The workflow now supplies it explicitly.

The separate [Quality run](https://github.com/NhanAZ/BedrockEngineeringSuite/actions/runs/52706379185)
failed on Windows in `TestGolemMCPLiveWait`. The test now separates its short
negative deadline from its successful live wait and checks the capture writer
error. See [FIX-0205](../fix-history.md#fix-0205---allow-time-for-live-mcp-capture-writes-on-windows).

## Validation and follow-up

The focused live-wait test passed 20 consecutive local runs. The workflow also
exercises a copied standalone consumer on the hosted PocketMine runner.
The full quality gate and actionlint are checked locally before committing.
Verify the new hosted Quality and Golem runs and download the consumer artifact
before closing the roadmap. The original hosted failure's exact cause remains
unconfirmed.
