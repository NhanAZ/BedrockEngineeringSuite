# AUDIT-0345 - Preserve archive folder name mappings

- Commit subject: `Preserve original archive folder names in the index`
- Change type: `runtime`
- Runtime impact: `yes`

## Scope and reason

The importer shortened resolved display names for folder paths but only indexed
the capture name and output folder. When the capture name was `pack.name`, the
resolved language value could not be recovered from the index alone.

New `archive-index.jsonl` rows include `display_name_before`,
`server_name_before` and `server_output_directory` alongside the existing
`output_directory`. The latter includes any collision suffix. The capture name
and archive hash retain their existing meanings. The folder shortening rule
and paths inside extracted ZIPs are unchanged.

## Validation

- `tools/format.ps1`, `tools/quality.ps1 -LowMemory` and `git diff --check` passed.
- Synthetic import and index tests cover resolved names, shortening, collision
  suffixes and reading an unchanged legacy row.
- Both executables were built. Archive compatibility tests passed with the
  stamped producer from baseline `0bc355880b61319fa076c615203226254687bae6`
  and Golem MCP enabled. Producer code is unchanged.

## Limits

Existing index rows are not backfilled. An unresolved `pack.name` produces an
empty `display_name_before`. No public server or live client was exercised.
No capture schema, keys or protocol behavior changed.
