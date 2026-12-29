# AUDIT-0414 — BTCP profile decoding

P2-B06 adds an opt-in decode path for BTCP. The container does not declare a
Bedrock protocol. The operator selects an exact local profile, and the import
requires a recorded decoder revision. The manifest identifies the selection
as an override. It does not certify the source protocol.

The importer preserves the full source and the original packet bodies.
Derived events reference their raw records and use the selected runtime's
existing directional packet pools. Unknown IDs remain unknown. Truncated
bodies and trailing bytes produce partial results with an error. An offline
capture lacks the negotiated item registry, so decoding stops before
registry-dependent item data. No resource pack is extracted or decrypted.

Synthetic tests cover decoded fields, unknown IDs, truncated and trailing
bytes, unavailable item context, raw preservation, parent links and the CLI
profile selection. The decoder fuzz target checks source immutability.
Project formatting, quality checks and the signed commit record the final
validation.
