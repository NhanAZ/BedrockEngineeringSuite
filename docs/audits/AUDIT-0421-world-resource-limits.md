# AUDIT-0421 — World resource limits and cancellation

P2-C03 retains the existing bounds. The [baseline](AUDIT-0419-world-export-baseline.md)
measured sparse synthetic updates, which provide insufficient evidence for a
new universal memory or disk threshold. Dense sections, registries and overlays
can have different costs.

Blocking reconstruction limits now identify the resource, observed amount,
limit and unit. The CLI emits a `world.limit` JSON diagnostic on stderr.
Existing issue and tail reporting remains available for partial observations.
The scratch-write bound counts cumulative logical writes, including rewrites.
It does not measure actual disk occupancy.

The `mcworld` path observes cancellation while scanning, reducing records,
writing columns and reading archive files. A canceled world must be discarded.
Temporary databases are closed and removed through the existing cleanup paths.
LevelDB compaction may complete before cancellation is observed. A partially
written ZIP must be discarded.

Focused tests cover the limit boundary, scratch-write reporting, canceled
archive reads and cleanup after cancellation during database creation. The
project quality gate is run before the signed commit.
