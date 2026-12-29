# AUDIT-0431 — External world merge

P2-D07 merges supported block layers and actors into a source-aware intermediate.
Offsets are explicit block coordinates and may cross chunk boundaries. First or
last input precedence resolves overlapping cells and actor identities. Per-cell
source indices, source IDs and offsets retain provenance. Block entities from an
overridden source are suppressed and counted.

The merge requires compatible storage, chunk, world and block palette versions.
Unresolved states, dimensions without known bounds and unsupported actors are
rejected before output. The report counts source record types omitted from the
intermediate, including biomes and world metadata. Original actor NBT remains
unchanged, so embedded references and coordinates are not rewritten. The output
is not a playable world archive.

Synthetic tests cover cross-chunk offsets, both precedence rules, actor identity
conflicts, block-entity suppression, incompatible palettes and bounds, and source
immutability. The CLI test checks required offsets and output. Live game behavior
was not validated.
