# Release compatibility matrix

This table separates the suite's selected profile, platform builds and server
evidence. A matching protocol number is useful for selection and does not
establish login, spawn or adapter compatibility. The [release validation
workflow](validation.md) records exact runtime revisions for public servers.

## Bedrock profiles and suite builds

| Bedrock game version | Protocol | Suite build or source | Availability |
| --- | --- | --- | --- |
| 1.26.71 stable | 2259 | `v0.10.0` at `e821aabee` and current development source | Bundled profile `stable-1.26.71`. The exact development commit is shown by `version` in stamped builds. |
| 1.26.60 / 1.26.61 stable | 2225 | [Historical codec review](research/protocol-1.26.60-1.26.61.md) | Historical reference. No separately signed suite runtime is supplied by this repository. |
| 1.26.50 / 1.26.51 stable | 2193 | [Runtime experiment](research/bedrock-runtime-model.md) and [historical protocol review](research/maintenance-2026-10-15.md) | Historical reference. The experiment does not publish an installable runtime. |

The current bundled runtime ID is `bundled`. An independently installed
runtime must have an exact profile, signed manifest and platform artifact
verified against the configured publisher key. The [profile guide](bedrock-profiles.md)
defines selection and support states. Historical rows do not enable selection
in the current binary.

| Suite platform | Build scope | Evidence |
| --- | --- | --- |
| Windows x64 | CLI and desktop ZIP target | Local Windows build and desktop tests passed during P3 work. Release artifacts require their own checksums and validation. |
| Linux x64 | CLI and Ubuntu 24.04 desktop target | Cross-build and shared workflow tests passed locally. Native execution is covered by the configured Linux CI job when run. |
| macOS arm64 | CLI and macOS 15 desktop target | Cross-build and shared workflow tests passed locally. Native execution and signing require the macOS runner and applicable signing authority. |

See the [platform guide](desktop-platforms.md) for packaging and signing
requirements. Development builds and configured CI targets do not establish
that a signed release exists for every platform.

## BDS builds

| BDS build | Platform | Client profile and evidence |
| --- | --- | --- |
| 1.26.71.1 stable | Windows amd64 | `stable-1.26.71` / 2259. Authenticated login and spawn passed with no custom pack and one synthetic pack. |
| 1.26.71.1 stable | Linux | Download link checked, installation and client flow untested. |
| 1.27.0.22 preview | Windows, Linux | Link checks only, client flow untested. |
| 1.21.0.03 stable | Linux | Historical link check only, client flow untested. |
| 1.6.0.15 stable | Windows | Historical link check only, client flow untested. |
| 1.19.50.21 preview | Windows, Linux | Historical link checks only, client flow untested. |

The [BDS compatibility record](bds-test-compatibility.md) links the test evidence
and explains the limits of download checks.

## Golem server adapters

The [pinned server support ledger](research/golem-server-support-ledger.md)
contains full source revisions, protocol sources and extension boundaries.
The [adapter priority review](research/golem-adapter-priority.md) and linked
audits distinguish source inspection from exercised behavior. Revisions below
identify reviewed source, and a passing probe can use a different release build.

| Server | Source revision | Protocol | Adapter evidence |
| --- | --- | --- | --- |
| Allay | `54744934c6` | 2225 | [Disposable player-entity conformance](audits/AUDIT-0398-allay-adapter.md) |
| Altay | `c175eb4672` | 2259 | [PHP companion](audits/AUDIT-0392-altay-adapter.md) |
| Amber | `df98fda7fd` | 2259 | [PHP companion](audits/AUDIT-0391-amber-adapter.md) |
| BasaltBE | `53245c87b4` | 2259 | [Blocked, no supported simulated-player registration](research/golem-basalt.md) |
| BetterAltay | `701fdd8110` | 2259 | [Blocked, API 3 incompatibility](research/golem-betteraltay.md) |
| Chorus | `97b309963b` | 2259 | [Synthetic Bevy players](audits/AUDIT-0406-chorus-adapter.md) |
| Cloudburst | `1bc9832ab3` | 2259 | [Headless conformance](audits/AUDIT-0397-cloudburst-adapter.md) |
| Cloudburst Nukkit | `b8ab2390cd` | 2259 | [Pinned conformance](audits/AUDIT-0394-cloudburst-nukkit-adapter.md) |
| Dragonfly | `0c07324ab0` | 2259 | [Sessionless player conformance](audits/AUDIT-0404-dragonfly-adapter.md) |
| Endstone | `7b49e46d85` | 2259 via BDS 1.26.71 | [Mailbox and synthetic actions](audits/AUDIT-0399-endstone-adapter.md) |
| JSPrismarine | `8a3f7c8650` | 2259 | [Node embedding test](audits/AUDIT-0407-jsprismarine-adapter.md) |
| LeviLamina | `8f40d94229` | 2225 via BDS 1.26.60 | [Build and live conformance blocked](research/golem-levilamina.md) |
| Lumi | `915d27295e` | 2225 | [Java conformance](audits/AUDIT-0401-lumi-adapter.md) |
| Nukkit PetteriM1 Edition | `c8fce87535` | 2259 | [Pinned conformance](audits/AUDIT-0396-nukkit-petteri-adapter.md) |
| Nukkit-MOT | `9dcdc9a1aa` | 2259 | [Pinned conformance](audits/AUDIT-0395-nukkit-mot-adapter.md) |
| PowerNukkitX | `64b5204606` | 2259 | [Java adapter conformance](audits/AUDIT-0393-powernukkitx-adapter.md) |
| PumpkinMC | `07c5eb1079` | 2259, work in progress | [Existing players only](audits/AUDIT-0405-pumpkin-adapter.md) |
| Serenity | `bdfd6e78fe` | 2193 | [Plugin pipeline, no network listener](audits/AUDIT-0408-serenity-adapter.md) |
| Vedrock | `c6decc6507` | 2259 | [Loopback network passed, adapter blocked](research/golem-vedrock.md) |

The PHP companion also supports PocketMine-MP at source `6a7cc02e9d`,
protocol 1001, and Axolotl-PM at `31a62bd1ae`, protocol 2259. The
[Golem adapter guide](golem-adapter.md) records the pinned revisions and
separate conformance scope. A server adapter's protocol is independent of
the suite's network-client profile.
