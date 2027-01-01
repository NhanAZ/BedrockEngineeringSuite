# Bedrock feature coverage

This is the coverage record reviewed for v0.13.0 against
`2e99f2d` and the release documentation changes. It updates the workflow
decisions in the [eleven-project audit](research/parity-audit-2026-12-20.md).
It describes the current source, including work after v0.10.0. It does not
attribute these changes to that release. For each future release, review this
record against the tagged source and its validation bundle and update the
revision and status before publishing.

**Complete** means the scoped workflow has an implementation and supporting
tests. **Partial** means a useful subset exists with a stated boundary.
**Blocked** means required evidence or a supported route is missing.
**Untested** means the stated environment or live flow has not been exercised.
These statuses do not establish drop-in compatibility with another project.

## Audited reference workflows

| Reference | Current coverage | Boundary and evidence |
| --- | --- | --- |
| gateway | Complete | Proxy forwarding, ordered capture and shared packet and endpoint filters. |
| spyglass | Partial | Measured field and byte navigation, typed filters and selected-byte export are implemented. Spans cover supported decoded fields only. Retail decoder call stacks remain outside scope. |
| bedrocktool | Partial | BTCP import and profile-based decoding, derived world and map exports, external world merging and map art are available for supported data. Realm and friend-session routes remain blocked. |
| gophertunnel | Complete | Versioned Go client and listener session APIs cover the supported suite operations. A general-purpose drop-in server framework is outside scope. |
| bedrock-protocol | Partial | Typed Go and TypeScript agent interfaces and examples are available. A general Node packet encoder and arbitrary send hooks remain outside scope. See [SDK audit](audits/AUDIT-0436-agent-sdk-support.md). |
| ProxyPass (Cloudburst) | Complete | Source-preserving import and explicit correlation navigation cover the audited gap. No correlation is inferred from timing. |
| ProxyPass (Kas-tle) | Complete | Concurrent proxy clients have isolated sessions and capture identities. Xbox session broadcasting remains outside scope. |
| ProxyPass (SculkCatalystMC) | Complete | Read-only forwarding and bidirectional capture cover the accepted workflow. Packet replacement remains excluded. See the [original scope decision](research/parity-audit-2026-12-20.md#reference-project-results). |
| gophertunnel-debug | Complete | Durable capture, statistics, filters and inspection cover the accepted workflow. An overwriting ring buffer is unnecessary for canonical evidence. See [capture format](capture-format.md). |
| MinecraftPacketDebugger | Partial | RakNet observations, bounded reassembly and sequence views cover supported cases. Ambiguous or unsupported fragments remain visible as limitations. |
| Wireshark | Partial | PCAP and PCAPNG import, Bedrock analysis, Upper PDU export and opt-in passive interface capture are available. General dissectors remain outside scope. Live interface capture needs a supported dumpcap installation and permissions. See [passive capture audit](audits/AUDIT-0447-passive-interface-capture.md). |

## Additional suite workflows

| Workflow | Status | Evidence and limits |
| --- | --- | --- |
| Version profiles and agent contracts | Complete | [Profile lifecycle](bedrock-profiles.md), [agent API](agent-api.md) and [historical runtime verification](audits/AUDIT-0460-historical-profile-verification.md). Installed builds require a trusted publisher and matching platform artifact. Historical builds have local signing and selection evidence. Live historical sessions remain untested. |
| BDS test instances | Partial | [BDS compatibility record](bds-test-compatibility.md) identifies tested builds. Download checks for other builds do not establish a successful login. |
| Controlled Golem testing | Partial | [Golem audit](audits/AUDIT-0470-golem-controlled-testing.md) covers observed block interactions, packet filters, managed GameTest commands and loopback NetherNet. Block lookup depends on observed updates. Live BDS behavior remains untested. |
| World-region experiments | Partial | [Region analysis](audits/AUDIT-0471-world-region-analysis.md) and [GameTest runner](audits/AUDIT-0472-bds-experiment-runner.md) are bounded examples. World setup and resource limits remain operator-managed. |
| Golem server adapters | Partial | The [pinned server ledger](research/golem-server-support-ledger.md) distinguishes tested adapters, source-only reviews and blocked extension surfaces. Tests apply to the listed revisions and workflows. |
| World reconstruction and external saves | Partial | [External merge audit](audits/AUDIT-0431-external-world-merge.md) covers compatible supported records. Unknown states, unsupported actors and unobserved terrain remain explicit. [Live map limits](audits/AUDIT-0449-live-map-cache-bounds.md) can evict live views while preserving canonical capture evidence. |
| Realm selection | Blocked | [P0-D01](research/bedrock-realm-target.md) did not verify a supported current route and owner-authorized join. The route remains unverified. |
| Friend-session selection | Blocked | [P0-D02](research/xbox-friend-session-target.md) did not verify a supported Minecraft-specific join. The route remains unverified. |
| Linux and macOS native desktop execution | Untested locally | [Platform guide](desktop-platforms.md) and [Linux](audits/AUDIT-0439-linux-native-workflows.md) and [macOS](audits/AUDIT-0442-macos-native-workflows.md) audits record cross-build checks. Native runner results and signing need their respective environments. |
| Live passive interface capture | Untested locally | [Passive capture audit](audits/AUDIT-0447-passive-interface-capture.md) records synthetic subprocess tests. The Windows development host lacked dumpcap and its capture driver. |
| Public server builds | Partial | [Release build evidence](release-build-evidence.md) identifies the tested client revision and protocol. Exact server software builds were not observed. |
| Public release spawn matrix | Complete | [Release validation audit](audits/AUDIT-0475-v013-live-validation.md) records six authenticated protocol-client spawn sessions at the runtime revision. The requested Enchanted OP SMP name resolved through the catalog's Skyblock entry. Retail rendering and gameplay remain untested. |

## Release interpretation

The [Golem CI guide](golem-ci.md) describes the completed CI testing workflow. This coverage
record describes the reviewed workflows and their limits. A complete scoped
workflow does not imply parity with every feature of a reference project.
Use the [release validation workflow](validation.md) for the exact tagged
runtime and keep historical results tied to their original revisions.
