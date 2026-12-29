# AUDIT-0415 — BTCP map and skin views

P2-B07 uses the explicitly selected local profile and the importer's linked
raw and decoded records. It rejects incomplete map decodes and skips
incomplete skins with a recorded error. Raw sequences remain the source
references. Imported sessions do not establish native protocol identity or
connection identity. Map updates without a connection identity remain separate
even when their map IDs match.

The existing map renderer and skin image/index writer are reused. Explicit
profile imports create disposable skin artifacts after capture verification.
The status identifies the profile override and source limitations. No packet
replay, network access or pack decryption is performed.

Synthetic CLI tests cover two independent map updates, an incomplete map,
source sequences, transparent skin pixels and the skin index. Existing native
map and live artifact tests cover the unchanged paths. The project quality
gate is run before the signed commit.
