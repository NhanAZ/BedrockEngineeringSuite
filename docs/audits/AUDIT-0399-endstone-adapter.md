# AUDIT-0399 - Endstone adapter

Commit subject `feat(golem): add Endstone adapter`.

The [pinned Endstone revision](https://github.com/EndstoneMC/endstone/commit/7b49e46d85e39fcd3a1d0ac4a6c47399209fff1b) uses [Apache-2.0](https://github.com/EndstoneMC/endstone/blob/7b49e46d85e39fcd3a1d0ac4a6c47399209fff1b/LICENSE). Its Git tree matches the `v0.11.18` tag. The [changelog](https://github.com/EndstoneMC/endstone/blob/7b49e46d85e39fcd3a1d0ac4a6c47399209fff1b/CHANGELOG.md) and installed package identify BDS 1.26.71 and protocol 2259. The [Python plugin API](https://github.com/EndstoneMC/endstone/blob/7b49e46d85e39fcd3a1d0ac4a6c47399209fff1b/docs/tutorials/create-your-first-plugin.md) provides scheduler and event hooks for existing players.

The adapter checks the installed distribution version and BDS protocol. The source reference in its journal identifies the reviewed source tree, and does not attest to a binary commit stamp. The public Python API has no supported player-creation method in the reviewed surface, so the adapter exposes existing players only. It advertises the supported actions and rejects `spawn`.

The [disposable conformance test](../../internal/golem/endstone_test.go) passed with the Windows 0.11.18 wheel and BDS 1.26.71.1. It exercised plugin startup, handshake, subscriptions, typed errors, cancellation, journal ordering and restart with online authentication enabled. Synthetic Python tests exercised player state, health, teleport and event ordering. Live authenticated player actions and events remain unverified. No retail client was used.

| Artifact | SHA-256 |
| --- | --- |
| Endstone Windows CPython 3.12 wheel | `b8bc5fc16ce8ba4678e0557b007e8aa959174c526de161272c6fbc09be5b81e1` |
| BDS executable | `b291c6ad67f821e3fefed46a0b6f11a18c9168de7b4f321c7db8d69ad3680cd0` |
| GolemAgent wheel | `840eab6de90130739b9875c1f597b6a206591221411d09cd42c596eb948af06e` |

Two independent plugin wheel builds produced the same hash. See the [build guide](../../integrations/golemagent-endstone/README.md).
