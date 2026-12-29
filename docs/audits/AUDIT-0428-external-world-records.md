# AUDIT-0428 — External world records

P2-D04 adds a source-aware stream of exact database keys and values, including
unknown records, and retains the original level.dat. Recognised chunk keys carry
their signed coordinates and dimension. Source identity is derived from the
logical content, so a folder and its archive have the same ID.

The [world save research](../research/world-save.md) links the pinned Dragonfly
sources for storage version 9, chunk version 42 and subchunk headers 8 and 9.
This boundary is deliberately conservative. Other versions produce a structured
compatibility report before callbacks or output begin. Record bodies remain
opaque for later interpretation. The stream can contain private player data.

Synthetic tests cover unknown bytes, signed addresses, identical logical source
IDs, source immutability, callback failures and unsupported header, storage,
chunk and subchunk versions. The CLI test checks the source and completion rows.
The reader does not establish that a world is playable.
