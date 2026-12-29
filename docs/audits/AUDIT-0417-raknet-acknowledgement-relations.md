# AUDIT-0417 — RakNet fragment and acknowledgement relations

P2-B09 extends the existing frame report with reliable and reliable sequenced
split layouts. The [wire research](../research/wire-fields.md#ordered-message-reconstruction)
records the pinned RakNet source and the limits of applying its structure to
Bedrock observations. Reliable fragments have no order index. Sequenced
fragments also require a matching sequence index. Conflicting fragments
remain unresolved.

ACK and NACK ranges are linked to earlier, uniquely observed data datagrams
only when connection, endpoints, direction and other scope fields match.
Duplicate wire numbers, overlapping ranges, missing scope and unobserved
numbers remain diagnostic. A complete identifier wrap may be invisible.
Relations cannot establish game-level delivery.

Synthetic tests cover all three reliable split classes, out-of-order parts,
ACK and NACK ranges, duplicate sequence numbers, unrelated connections,
missing identity, overlapping ranges and bounds. Existing wire and frame
tests cover malformed datagrams and fragment conflicts. The project quality
gate is run before the signed commit.
