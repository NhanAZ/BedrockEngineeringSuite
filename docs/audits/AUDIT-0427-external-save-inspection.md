# AUDIT-0427 — External save inspection

P2-D03 adds `inspect --format world-save` for an explicitly selected world
directory or `.mcworld` archive. It reports selected level.dat fields and counts
of recognised database key shapes, including a count of unknown keys. It does
not decode record values or imply that an inspected save is playable.

The [world save research](../research/world-save.md) records the format sources.
The pinned Dragonfly `server/world/mcdb/keys.go` defines the key tags, and
`server/world/mcdb/leveldat/level_dat.go` defines the little-endian header.
The existing Bedrock LevelDB dependency reads a private temporary database
copy. The source is never opened for writing. Archive paths and entry types are
checked before use, and NBT lengths and nesting are bounded before reading.

Synthetic tests compare directory and archive results and source hashes, reject
unsafe and duplicate paths, symlinks, malformed NBT and invalid database
manifests, and check cancellation. The CLI test covers output and filter
rejection. Concurrently changing saves can be inconsistent. No retail client
validation was performed.
