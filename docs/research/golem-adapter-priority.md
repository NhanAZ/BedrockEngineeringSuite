# Golem adapter implementation priority

Reviewed 2026-12-29 for P0-B02. The [support ledger](golem-server-support-ledger.md) records the exact upstream revisions, licenses and source evidence. The order below uses qualitative user impact, reuse of the existing companion, protocol compatibility, extension surface and disposable setup effort. No server popularity measurements were available. A higher rank does not establish Golem support.

## Order

| Rank | Roadmap item | Source protocol | Reason |
| --- | --- | --- | --- |
| 1 | P2-A03 · Amber | 2259 | Local PHP API 5 probe passed twice. Closest to the existing PHP companion, with NetherNet disabled for the probe. |
| 2 | P2-A02 · Altay | 2259 | Local PHP API 5 probe passed on 5.46.1. NetherNet started locally. Test the pinned newer revision separately. |
| 3 | P2-A16 · PowerNukkitX | 2259 | The pinned Java adapter and server build passed disposable conformance. Its advertised action subset is documented separately. |
| 4 | P2-A08 · Cloudburst Nukkit | 2259 | The pinned Java adapter passed disposable conformance. |
| 5 | P2-A15 · Nukkit-MOT | 2259 | The pinned Java adapter passed its own disposable conformance run. |
| 6 | P2-A14 · Nukkit PetteriM1 Edition | 2259 | The pinned Java 17 adapter passed its own disposable conformance run. |
| 7 | P2-A07 · Cloudburst | 2259 | The pinned Java 25 adapter passed disposable headless conformance. |
| 8 | P2-A01 · Allay | 2225 | The pinned Java 21 adapter passed disposable player-entity conformance. |
| 9 | P2-A10 · Endstone | 2259 via BDS 1.26.71 | The Python adapter passed disposable BDS mailbox conformance and synthetic player-action tests. Live player actions remain unverified. |
| 10 | P2-A05 · BetterAltay | 2259 | [API 3 rejects the pinned Golem runtime](golem-betteraltay.md). Network login timed out in the local probe. |
| 11 | P2-A13 · Lumi | 2225 | [Java 21 disposable conformance passed](../audits/AUDIT-0401-lumi-adapter.md) with protocol 2225. |
| 12 | P2-A04 · BasaltBE | 2259 | [C# plugin surface](golem-basalt.md) has no supported simulated-player registration at the pinned revision. |
| 13 | P2-A12 · LeviLamina | 2225 via BDS 1.26.60 | [Native simulated-player API](golem-levilamina.md) requires a Windows C++ toolchain and matching BDS. Build and live conformance remain blocked. |
| 14 | P2-A09 · Dragonfly | 2259 | [World transactions and sessionless player entities](../audits/AUDIT-0404-dragonfly-adapter.md) passed disposable conformance. |
| 15 | P2-A17 · PumpkinMC | 2259, work in progress | [Pinned WASM adapter verified on the released server](../audits/AUDIT-0405-pumpkin-adapter.md); existing online players only. |
| 16 | P2-A06 · Chorus | 2259 | [Pinned Bevy adapter](../audits/AUDIT-0406-chorus-adapter.md) verified with synthetic player entities. |
| 17 | P2-A11 · JSPrismarine | 2259 | [Node embedding adapter](../audits/AUDIT-0407-jsprismarine-adapter.md) tested with a disposable package export workaround. |
| 18 | P2-A18 · Serenity | 2193 | [Pinned plugin pipeline](../audits/AUDIT-0408-serenity-adapter.md) verified without a network listener. |
| 19 | P2-A19 · Vedrock | 2259 | [Loopback network validation](golem-vedrock.md) passed. The running server's world is private and no plugin lifecycle is exposed. |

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
