# AUDIT-0426 — Item-frame map art

P2-D02 joins observed map updates to block-entity item frames using the
frame's position, resolved block facing, item rotation and map UUID. It
preserves unplaced frames, unused tiles, rejected updates and world issues.
Repeated map IDs can occupy multiple observed frames.

The pinned [Geyser item-frame implementation](https://github.com/GeyserMC/Geyser/blob/1e292fe20d4a38bf5230cb49df1ebfa85af50a12/core/src/main/java/org/geysermc/geyser/entity/type/ItemFrameEntity.java)
uses `facing_direction`, `Item` and `ItemRotation` in degrees. Its
[map item translator](https://github.com/GeyserMC/Geyser/blob/1e292fe20d4a38bf5230cb49df1ebfa85af50a12/core/src/main/java/org/geysermc/geyser/item/type/MapItem.java)
writes the long `map_uuid` tag. The
[PocketMine frame reader](https://github.com/pmmp/PocketMine-MP/blob/6a7cc02e9dff59b69241aa0bcffdb9903ce86beb/src/block/tile/ItemFrame.php)
also handles legacy byte rotation.

Synthetic tests cover all six faces, holes, duplicate IDs, rotation, missing
textures and unsupported orientation. The CLI test exercises capture reading
and stitching. The projection uses a documented north-up convention for
horizontal faces. Live game rendering was not verified.
