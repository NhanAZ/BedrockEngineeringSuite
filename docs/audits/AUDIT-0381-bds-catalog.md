# AUDIT-0381 - Local BDS build catalog

- Commit subject: `feat(server): define verified BDS build catalog`
- Change type: local catalog contract

The catalog records exact build selections, official archive URLs, metadata
provenance, expected size and available source checksums. Validation checks
structure and consistency. It cannot authenticate metadata or archive bytes
without reading the source and the artifact.

Synthetic tests cover all platform and channel combinations, exact version
selection, pinned community records, malformed and contradictory entries,
duplicate JSON keys and size limits. No BDS binaries or community catalog
data are bundled.
