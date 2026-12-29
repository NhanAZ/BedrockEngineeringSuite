# AUDIT-0430 — External world actors

P2-D06 reads legacy entity streams, block-entity streams and modern actor
records linked through chunk digests. It retains each original NBT compound,
source ID, key digest and ordinal. Identifiers and positions are projected
only from correctly typed tags. Unknown tags remain in the raw NBT.

The [world save research](../research/world-save.md) records the Microsoft
actor storage guide and pinned Dragonfly reader. Missing and duplicate links,
malformed NBT, missing fields and positions outside the referenced chunk are
reported. Unreferenced actors remain unresolved. The reader bounds its actor
index and fails explicitly if that limit is reached.

Synthetic tests cover modern and legacy records, block entities, unknown tags,
missing and orphaned actors, malformed NBT and source immutability. The CLI
test checks the report. No live game or arbitrary custom actor behavior was
validated.
