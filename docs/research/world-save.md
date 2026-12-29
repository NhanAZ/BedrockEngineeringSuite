# World save evidence and boundaries

Reviewed 2026-12-14. The [initial section view](world-sections.md) leaves block actor data opaque and preserves runtime IDs. FIX-0063 retains raw startup data. FIX-0149 and [AUDIT-0200](../audits/AUDIT-0200-nbt-fixed-width-arrays.md) cover fixed array allocation. Neither resolves palette order, block entities or disk storage. These are new offline capabilities. Do not change capture v1, the packet codec or the login flow.

## Evidence

- Mojang/bedrock-protocol-docs v1.26.70 at c4d38cbcd57c2428306073643a07278142021f0f, Minecraft EULA reference. json/BlockActorDataPacketPayload.json places position before actor tags. json/StartGamePacketPayload.json reports whether block network IDs are hashes. The local MIT gophertunnel packet/start_game.go describes the Blocks list as custom entries. The flag is not a vanilla block dictionary.
- The local packet/block_actor_data.go and protocol/reader.go use three signed varints before network little-endian NBT. The nbt/encoding.go and decode.go tag, integer, length and list conventions distinguish network varints from fixed disk integers. A generic map round trip can lose the element type of an empty list. Bound tag depth, counts and input before allocating. Retain the typed disk representation with a readable projection.
- df-mc/dragonfly MIT, 9e625a7cfffd3c8046bbd39d47f2918509ecb27c, version 1.26.70. server/session/chunk.go writes a zero marker before consecutive block actor compounds for full columns and appends them directly for sub-chunks, including separate data on cache hits. bedrock-tool/bedrocktool 6693a4efb524ea4bb0824ee46553ac4df2a2a4ac, GPL v3 text, handlers/worlds/chunk.go also reads consecutive compounds with x, y and z. Preserve unexplained tails.
- Dragonfly server/world/block_state.go reads consecutive network NBT compounds. block_registry.go orders names stably by FNV-1 64. network_block_hash.go uses FNV-1a 32 on a nameless little-endian compound with name and sorted states, excluding version, and reserves 0xfffffffe for minecraft:unknown. A matching operator-supplied runtime palette is required. Do not guess custom permutations or fetch a dictionary during inspection. The reviewed external server/world/block_states.nbt has SHA-256 51dd86845922794a3973aeed9b84a88be596b048255757dd9f880112aac9c9d6. No palette is redistributed.
- Dragonfly server/world/mcdb/keys.go, db.go, leveldat/data.go, leveldat/version.go and leveldat/level_dat.go specify the little-endian coordinate keys, chunk version 42, finalisation 2, 512-byte height prefix, block entity stream, storage version 9 and level.dat header 10. server/world/chunk/encode.go and encoding.go write version 9 sections, disk palettes and LE block states. The [file extension guide](https://learn.microsoft.com/en-us/minecraft/creator/documents/minecraftfileextensions) describes the ZIP container. The [level format reference](https://minecraft.wiki/w/Bedrock_Edition_level_format) cross-checks the keys.
- df-mc/goleveldb v1.1.9 at e85415c04dab8522f9f67f66e1d25511478c1769, BSD-2-Clause, matches Dragonfly's dependency and the reviewed upstream HEAD. Its leveldb/opt/options.go supports Bedrock raw deflate. Prefer its public writer to implementing LevelDB journals, tables and recovery. The dependency is for disk storage only. No copied implementation, world data, palette or assets are included.

The external record reader uses the conservative version boundary in
[Dragonfly's database writer](https://github.com/df-mc/dragonfly/blob/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb/server/world/mcdb/db.go)
and [subchunk decoder](https://github.com/df-mc/dragonfly/blob/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb/server/world/chunk/decode.go),
both MIT at revision 0c07324ab0b81a36fd4db54c55d3ed72ebc403cb. The database
writer uses chunk version 42 and the decoder handles subchunk versions 8 and 9.
The reader rejects other observed versions rather than assuming compatibility.
Raw records remain available for later interpretation. The source ID covers the
exact level.dat and logical database key/value pairs in sorted order.

The [Dragonfly dimension ranges](https://github.com/df-mc/dragonfly/blob/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb/server/world/dimension.go)
give the standard ranges for IDs 0, 1 and 2. Its
[palette size definitions](https://github.com/df-mc/dragonfly/blob/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb/server/world/chunk/palette.go)
and [disk encoding](https://github.com/df-mc/dragonfly/blob/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb/server/world/chunk/encoding.go)
describe padded storage words and little-endian palette counts and NBT.
These sources do not establish the registry for an arbitrary external world.
Preserve named states and mark custom or unknown names unresolved. Do not infer
custom dimension bounds or assign runtime IDs from names alone.

The [Microsoft actor storage guide](https://learn.microsoft.com/en-us/minecraft/creator/documents/actorstorage?view=minecraft-bedrock-stable)
describes legacy per-chunk actor streams and modern individual actor keys with
chunk digests. The pinned [Dragonfly database reader](https://github.com/df-mc/dragonfly/blob/0c07324ab0b81a36fd4db54c55d3ed72ebc403cb/server/world/mcdb/db.go)
reads each digest as consecutive little-endian 64-bit IDs and reads block
entities as consecutive little-endian NBT compounds. Retain the original NBT
for unknown tags and report missing or ambiguous references.
