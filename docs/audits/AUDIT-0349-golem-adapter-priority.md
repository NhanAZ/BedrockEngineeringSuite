# AUDIT-0349 - Prioritize Golem server adapters

- Commit subject: `docs: prioritize Golem server adapters`
- Change type: documentation
- Runtime impact: no

## Intent and scope

Record the P0-B02 implementation order in the [priority review](../research/golem-adapter-priority.md) and reorder the P2-A rows in the [roadmap](https://github.com/NhanAZ/BedrockEngineeringSuite/blob/e772f191b68703014df4a9cc8facec68b1c45e70/docs/roadmap.md). Stable TODO IDs and planned commit subjects remain unchanged.

## Evidence and provenance

The [support ledger](../research/golem-server-support-ledger.md) pins the upstream source evidence. Amber 1.8.0 and Altay 5.46.1 release PHAR digests matched GitHub's asset digests. A synthetic API 5 plugin loaded and stopped on both servers. Amber required disabling NetherNet because ext-rtc was unavailable. Altay's tested release precedes the ledger revision. Other routes and Golem conformance remain untested.

## Validation

Local plugin-load smoke checks passed as described in the priority review. `tools/format.ps1`, `tools/quality.ps1 -LowMemory` and `git diff --check` passed. Static analysis reported zero issues and the vulnerability scan found no vulnerabilities.

## Live validation and follow-up

No Bedrock client joined. The local smoke checks establish plugin lifecycle access only. P1-B03 and individual adapter tasks must verify supported actions and failure handling. No runtime impact.
