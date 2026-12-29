# Golem adapter implementation priority

Reviewed 2026-12-29 for P0-B02. The [support ledger](golem-server-support-ledger.md) records the exact upstream revisions, licenses and source evidence. The order below uses qualitative user impact, reuse of the existing companion, protocol compatibility, extension surface and disposable setup effort. No server popularity measurements were available. A higher rank does not establish Golem support.

## Order

| Rank | Roadmap item | Source protocol | Reason |
| --- | --- | --- | --- |
| 1 | P2-A03 · Amber | 2259 | Local PHP API 5 probe passed twice. Closest to the existing PHP companion, with NetherNet disabled for the probe. |
| 2 | P2-A02 · Altay | 2259 | Local PHP API 5 probe passed on 5.46.1. NetherNet started locally. Test the pinned newer revision separately. |
| 3 | P2-A16 · PowerNukkitX | 2259 | The pinned Java adapter and server build passed disposable conformance. Its advertised action subset is documented separately. |
| 4 | P2-A08 · Cloudburst Nukkit | 2259 | Current protocol and Java PluginBase. The JAR route is documented, with no local probe yet. |
| 5 | P2-A15 · Nukkit-MOT | 2259 | Current protocol and Java PluginBase. Similar deployment to Nukkit, with fork-specific conformance required. |
| 6 | P2-A14 · Nukkit PetteriM1 Edition | 2259 | Current protocol and Maven build. Java 17 is an additional toolchain to provision. |
| 7 | P2-A07 · Cloudburst | 2259 | Current codec and Java plugin API. Java 25 and a separate server distribution increase setup work. |
| 8 | P2-A01 · Allay | 2225 | Documented JVM API and Java 21 route. Older default codec needs a compatibility check. |
| 9 | P2-A10 · Endstone | 2259 via BDS 1.26.71 | Python and C++ plugins on BDS. A matching BDS installation adds a separate lifecycle and platform dependency. |
| 10 | P2-A05 · BetterAltay | 2259 | PHP plugin ecosystem, with API 3 requiring a distinct compatibility assessment. |
| 11 | P2-A13 · Lumi | 2225 | Java PluginBase and runnable JAR, with an older current protocol. |
| 12 | P2-A04 · BasaltBE | 2259 | C# plugin surface and .NET server source. A simulated-player implementation and repeatable build remain unverified. |
| 13 | P2-A12 · LeviLamina | 2225 via BDS 1.26.60 | Native mod API tied to a matching Windows BDS build. Additional native toolchain and version constraints. |
| 14 | P2-A09 · Dragonfly | 2259 | Go handler observes existing players. Verify a supported simulated-player creation route before implementing. |
| 15 | P2-A17 · PumpkinMC | 2259, work in progress | Wasm plugin host exists. Bedrock listener and action coverage require verification. |
| 16 | P2-A06 · Chorus | 2259 | Rust successor has Bevy plugins. The old Kotlin repository is archived and the successor needs separate test setup. |
| 17 | P2-A11 · JSPrismarine | 2259 wire codec | Documented behavior-pack route depends on BDS. A host-side Golem attachment point remains unverified. |
| 18 | P2-A18 · Serenity | 2193 | TypeScript plugin API exists. Older protocol limits current-client compatibility. |
| 19 | P2-A19 · Vedrock | 2259 dependency | V modules and configuration are visible. A supported simulated-player hook remains unverified. |

The first two entries have local plugin-load evidence. All other test routes remain proposals. A plugin load proves lifecycle access only. Each adapter still needs its own supported simulated-player actions and P1-B03 conformance evidence. If investigation finds no supported extension point, follow the P2-A blocked-item rule and record the best supported network workflow separately. The existing PocketMine-MP and Axolotl-PM companion remains under P1-E04. Falcon is discovery only.

## Disposable plugin-load evidence

- Amber [v1.8.0](https://github.com/Amber-PM/Amber/releases/tag/v1.8.0), source `df98fda7fd3c0138897dbc5ecfa51bb99abc9bdb`, release PHAR SHA-256 `303dc150fc00d11d479720d8c39297a7448cd03c111176f2ac623120ade1ea3d`. Two starts enabled the probe and stopped cleanly. The default start failed because the installed PHP lacked ext-rtc. The successful runs explicitly disabled NetherNet in the isolated configuration. No client joined and no Golem action was tested.
- Altay [5.46.1](https://github.com/altayofficial/Altay/releases/tag/5.46.1), source `4046697866aaafd874a56413741c4773de05781b`, release PHAR SHA-256 `da44c3358baa3a79623af9451822d86fd32fd71db0bd6267b880b934f959a781`. One start enabled the probe and stopped cleanly with NetherNet listening. The ledger's default-branch revision is two commits ahead of this release. Its behavior remains untested.

The hashes matched the GitHub release asset digests. The probe used PHP 8.4.28 on Windows, API 5.0.0, loopback addresses and isolated world directories. The server logged the probe's enable and disable events and the ready message. To reproduce, place the release PHAR in a fresh directory, package the following files as a plugin PHAR, and start the server with `--no-wizard --disable-ansi`. Bind `server-ip` to `127.0.0.1`, choose an unused `server-port`, then enter `stop` after the ready message. For the Amber plugin-only check, set `network.nethernet.enabled` to false in `pocketmine.yml`. Testing current client connectivity requires the supported WebRTC runtime.

`plugin.yml`

```yaml
name: LedgerProbe
main: LedgerProbe\Probe
version: 1.0.0
api: 5.0.0
load: POSTWORLD
```

`src/LedgerProbe/Probe.php`

```php
<?php
namespace LedgerProbe;

use pocketmine\plugin\PluginBase;

final class Probe extends PluginBase{
    protected function onEnable() : void{
        $this->getLogger()->info("LedgerProbe enabled");
    }
}
```

Package the two files with PHP's Phar extension or the server's supported development tooling. Record the exact server revision, artifact hash, configuration and observed result when testing an adapter.
