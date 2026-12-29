# AUDIT-0425 — Top-down world rendering

P2-D01 adds a binary `world-png` inspect format using the existing world
reconstruction and palette resolution. Synthetic tests cover multiple
dimensions, custom blocks, missing cells, unknown IDs, texture precedence,
unsafe paths, mixed flows and image bounds. A CLI test checks PNG output and
the separate coverage report.

The [Microsoft blocks reference](https://learn.microsoft.com/en-us/minecraft/creator/reference/content/blockreference/examples/blocksjsonfilestructure?view=minecraft-bedrock-stable)
describes texture aliases and face selection. The
[Mojang atlas schema](https://github.com/Mojang/bedrock-schemas/blob/e997f4ea06f3583ab8ebbfadf82fd166aec292e4/schemas/rp/textures/terrain_texture.schema.json)
and [sample block definitions](https://github.com/Mojang/bedrock-samples/blob/8f675ac1018d3c170a8cc1027421275c7867ad2b/resource_pack/blocks.json)
show the local files used for lookup. No sample assets are included.

The image shows the highest observed primary block, which may be below
unobserved cells. Missing columns and unresolved textures have distinct colors.
The renderer does not simulate block geometry, biome tinting or texture
variants. See [the usage guide](../analysis-and-export.md#top-down-world-images)
for limits and diagnostics.
