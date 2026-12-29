# AUDIT-0424 — Custom dimension bounds

P2-C06 consumes selected DimensionData packets and retains their source,
minimum, height and derived inclusive maximum. The
[research note](../research/world-dimension-bounds.md) records the interpretation
and conflicting implementations. No live custom-dimension capture was used.

Synthetic tests cover aligned and invalid ranges, missing definitions, custom
biome sections, source isolation, conflicting composed captures and rejection
of unsupported custom-dimension saves. The existing standard-dimension writer
is unchanged. The project quality gate checks the remaining packages.
