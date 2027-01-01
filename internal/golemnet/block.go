package golemnet

import (
	"context"
	"errors"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const maxBlockUpdates = 65536

type inputPose struct {
	position   mgl32.Vec3
	yaw, pitch float32
}

type blockInteraction struct {
	position protocol.BlockPos
	face     int32
	hit      mgl32.Vec3
}

// UseBlock sends a normal item interaction with a block whose primary-layer
// runtime ID was observed in this session. A successful write does not prove
// that the server accepted or applied the interaction.
func (c *Client) UseBlock(ctx context.Context, slot int, pos protocol.BlockPos, face int32) error {
	// Face centres are relative to the block's lower north-west corner.
	hits := [...]mgl32.Vec3{{0.5, 0, 0.5}, {0.5, 1, 0.5}, {0.5, 0.5, 0}, {0.5, 0.5, 1}, {0, 0.5, 0.5}, {1, 0.5, 0.5}}
	if face < 0 || face >= int32(len(hits)) {
		return errors.New("block face must be between 0 and 5")
	}
	return c.useItem(ctx, slot, &blockInteraction{position: pos, face: face, hit: hits[face]})
}

// observeBlockUpdates retains only primary-layer changes. Chunk payloads may
// replace earlier values, so invalidate affected entries conservatively.
func (c *Client) observeBlockUpdates(value packet.Packet) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	store := func(pos protocol.BlockPos, id uint32) {
		if _, exists := c.blockUpdates[pos]; !exists && len(c.blockUpdates) >= maxBlockUpdates {
			clear(c.blockUpdates)
		}
		c.blockUpdates[pos] = id
	}
	switch v := value.(type) {
	case *packet.UpdateBlock:
		if v.Layer == 0 {
			store(v.Position, v.NewBlockRuntimeID)
		}
	case *packet.UpdateBlockSynced:
		if v.Layer == 0 {
			store(v.Position, v.NewBlockRuntimeID)
		}
	case *packet.UpdateSubChunkBlocks:
		for _, b := range v.Blocks {
			store(b.BlockPos, b.BlockRuntimeID)
		}
	case *packet.LevelChunk:
		for pos := range c.blockUpdates {
			if pos[0]>>4 == v.Position[0] && pos[2]>>4 == v.Position[1] {
				delete(c.blockUpdates, pos)
			}
		}
	case *packet.SubChunk, *packet.ChangeDimension:
		clear(c.blockUpdates)
	}
}
