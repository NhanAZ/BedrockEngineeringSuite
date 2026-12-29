# AUDIT-0380 - Packet detail filter actions

- Commit subject: `feat(viewer): apply filters from packet details`
- Change type: local viewer filtering
- Capture schema and runtime traffic are unchanged.

Metadata actions use observed event values. Measured scalar actions build
predicates for the recorded decoded view of the same packet name. They do
not associate separate observations or guarantee a matching decoded event.
Suggestions from indexed metadata are exposed only after capture verification.
The shared Go parser validates suggestions and the combined expression before
the viewer changes its active filter.

Go tests cover escaped literals, unknown fields, bounded suggestions and
precise integer values. Chromium exercises a measured field against a
synthetic decoded event and checks that a rejected expression leaves the
previous filter intact.
