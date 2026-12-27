# Bedrock 1.26.71 protocol review

## Decision

Select stable client metadata 1.26.71 with network protocol 2259. The released
schema comparison changes descriptive skin image constraints only. Keep the
existing packet codecs, raw observation boundaries, and capture schema v1.

## Evidence

| Claim | Source and revision | Cross-check and decision |
| --- | --- | --- |
| Stable release 1.26.71 uses protocol 2259 | [Mojang release](https://github.com/Mojang/bedrock-protocol-docs/releases/tag/v1.26.71), tag commit [dce46076462ac277d023710900563406987e77d2](https://github.com/Mojang/bedrock-protocol-docs/commit/dce46076462ac277d023710900563406987e77d2) | The release notes and tag agree. Select the stable tag version for client metadata. |
| Only two schema files change between 1.26.70 and 1.26.71 | [Immutable comparison](https://github.com/Mojang/bedrock-protocol-docs/compare/c4d38cbcd57c2428306073643a07278142021f0f...dce46076462ac277d023710900563406987e77d2) | AnimatedImageData.SkinImage and SerializedSkin.CapeImageData and ImageData gain a runtime-constraint description. Field types, references and ordinal indices remain unchanged. No packet layout change is established. |
| Image bytes must match width × height × 4 | Mojang [AnimatedImageData](https://github.com/Mojang/bedrock-protocol-docs/blob/dce46076462ac277d023710900563406987e77d2/json/AnimatedImageData.json), [SerializedSkin](https://github.com/Mojang/bedrock-protocol-docs/blob/dce46076462ac277d023710900563406987e77d2/json/SerializedSkin.json), [SkinImage](https://github.com/Mojang/bedrock-protocol-docs/blob/dce46076462ac277d023710900563406987e77d2/json/SkinImage.json) | The existing gophertunnel skin validator checks skin, cape and animation lengths. Its [upstream source](https://github.com/Sandertv/gophertunnel/blob/50defa730ee5f2e77ad2bf3973d3bdc9a3ac05ba/minecraft/protocol/skin.go) provides the selected codec. [Cloudburst ImageData](https://github.com/CloudburstMC/Protocol/blob/3d772e045df868c860e9bd48dac7a2a91b03083/bedrock-codec/src/main/java/org/cloudburstmc/protocol/bedrock/data/skin/ImageData.java) uses four bytes per pixel for its standard sizes, but its explicit-dimensions factory does not enforce this constraint. Retain the existing validation and raw capture path. |

The Mojang repository's [license notice](https://github.com/Mojang/bedrock-protocol-docs/blob/dce46076462ac277d023710900563406987e77d2/LICENSE) refers to the Minecraft EULA. The schemas are reference evidence and are not copied into the product. The selected gophertunnel source is MIT and Cloudburst is Apache-2.0. No new third-party code is imported.

The review establishes schema equivalence for the released files, not live server interoperability. The version advertised by a client can affect server decisions even when the network protocol is unchanged.
