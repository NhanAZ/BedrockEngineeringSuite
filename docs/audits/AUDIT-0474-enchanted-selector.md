# AUDIT-0474 - Use the Enchanted OP SMP selector

- Commit subject: `Use Enchanted OP SMP as the requested selector`
- Change type: `compatibility`
- Runtime impact: `yes`, Experience name resolution

## Evidence and scope

The maintainer requested the OP SMP name. An authenticated lookup of that exact
name returned not found. The [historical catalog record](../server-targets.md#historical-selector-observations)
associates the Skyblock entry with the OP SMP route. A separate Skyblock
connection attempt reached the NetherNet status probe and timed out before
capture creation. Current route identity and connectivity remain unverified.

Prefer an exact catalog match. Only when the OP SMP name is absent, try the
historical Skyblock name. Preserve the requested selector and resolved catalog
name in capture metadata. Pack ordering and traversal accept both names.

## Validation

Focused tests cover exact-name precedence, fallback, missing entries, duplicate
pack targets and folder grouping. A fresh release matrix is required for the
changed runtime revision. No live spawn is claimed for the fallback.
