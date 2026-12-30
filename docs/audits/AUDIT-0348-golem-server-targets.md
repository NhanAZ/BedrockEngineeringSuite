# AUDIT-0348 - Verify Golem server adapter targets

- Commit subject: `research: verify Bedrock server adapter targets`
- Change type: documentation
- Runtime impact: no

## Intent

Establish the evidence needed to choose Golem server adapters without treating a plugin API as proof of simulated-player compatibility.

## Scope

Add the [server support ledger](../research/golem-server-support-ledger.md) and mark P0-B01 complete in the [roadmap](https://github.com/NhanAZ/BedrockEngineeringSuite/blob/e772f191b68703014df4a9cc8facec68b1c45e70/docs/roadmap.md). No runtime, protocol or adapter code changes.

## Evidence and provenance

The ledger pins upstream commits, source files and license texts for all P2-A candidates, the existing PHP companion targets and the newly discovered Falcon. It distinguishes the archived Kotlin Chorus from its Rust successor and records PocketMine-MP's end-of-support announcement. Protocol values come from source constants, pinned dependencies or documented BDS version mappings. Proposed local routes remain untested.

## Validation

`tools/format.ps1`, `tools/quality.ps1 -LowMemory` and `git diff --check` passed. The quality gate completed tests, builds, static analysis with zero issues and the vulnerability scan with no findings. Source paths and immutable revisions were checked against the downloaded upstream files.

## Live validation

Not observed. No server was launched and no Golem conformance claim was added.

## Limitations and follow-up

P0-B02 will rank candidates. P1-E04 and P1-B03 remain responsible for exercised conformance. The ledger records unverified extension capabilities and separates third-party license terms from host software.
