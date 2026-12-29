# AUDIT-0420 — World capture overlay precedence

P2-C02 exercises the existing paged save reducer with two synthetic native
captures in both selection orders. Both sources contain a conflicting chunk,
block update, entity and block entity. The later selected source wins at the
overlapping positions and unique entity ID. The test also checks the exported
archive's source order and counts.

Capture IDs and selection order are retained in the archive's source report.
Individual block and block-entity sequences are local to their source capture.
The section's in-memory source index identifies its latest overlapping source.
The archive does not provide a separate source index for every block cell.

The focused test passed for both orders. The project quality gate was run
before the signed commit. No real captures were used.
