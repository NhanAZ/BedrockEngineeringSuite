# AUDIT-0423 — Unresolved custom states

P2-C05 adds synthetic regressions for a missing custom block name, an
incomplete permutation set and an unknown runtime ID after a successful
registry binding. Both indexed and hashed modes retain the unbound declaration
and emit a null block state for unresolved observations. Saving rejects the
unbound registry or unknown ID before writing an archive.

The tests exercise the existing binding, resolution and save paths. No protocol
or runtime behavior changed. No private palette or capture was used.
