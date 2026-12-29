# AUDIT-0429 — External block states

P2-D05 maps disk subchunks into source-addressed layers with palette entries and
cell indices. The reader preserves the original state NBT. It does not assign
runtime IDs or claim that a named state exists in the current registry. Custom
and unknown names remain unresolved. Unsupported dimension bounds, malformed
storage and sections outside known ranges are reported.

The [world save research](../research/world-save.md) links the pinned Dragonfly
dimension, palette and disk encoding sources. The supported ranges are for
standard dimensions. No custom height is inferred from the observed sections.

Synthetic tests cover packed indices, uniform storage, custom names, unknown
dimensions, section mismatches, invalid indices and source immutability. The CLI
test checks the report. Actual gameplay and arbitrary custom registries were not
validated.
