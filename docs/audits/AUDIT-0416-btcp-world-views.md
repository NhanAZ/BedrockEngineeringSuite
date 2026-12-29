# AUDIT-0416 — BTCP world views

P2-B08 feeds linked, completely decoded BTCP records to the existing world
reducer. It retains raw source sequences for sections and issues. Partial
decodes are reported and excluded. The selected profile is an operator
override. BTCP does not identify connections, so reconstruction assumes a
single ordered stream per subclient. The summary identifies this uncertainty,
missing StartGame and multiple StartGame observations.

Single-source world saves retain the override and limitations in their source
report. Existing palette, StartGame and flow checks still apply. Imported
sources cannot be overlaid. Missing cache data and registries continue to
produce the existing diagnostics. Resource packs are never decrypted.

Synthetic CLI tests cover a StartGame, chunk, block update, incomplete update,
source sequence references and a private in-memory save archive with its
provenance report. Existing native world tests remain in the quality gate.
