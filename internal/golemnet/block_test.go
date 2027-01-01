package golemnet

import (
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestBlockUpdatesAreScopedAndInvalidated(t *testing.T) {
	a, b := &Client{blockUpdates: make(map[protocol.BlockPos]uint32)}, &Client{blockUpdates: make(map[protocol.BlockPos]uint32)}
	pos := protocol.BlockPos{-1, 64, 17}
	a.observeBlockUpdates(&packet.UpdateBlock{Position: pos, NewBlockRuntimeID: 0})
	if id, ok := a.blockUpdates[pos]; !ok || id != 0 {
		t.Fatal("zero runtime ID was lost")
	}
	if _, ok := b.blockUpdates[pos]; ok {
		t.Fatal("block state leaked between clients")
	}
	a.observeBlockUpdates(&packet.UpdateBlock{Position: pos, NewBlockRuntimeID: 4, Layer: 1})
	if a.blockUpdates[pos] != 0 {
		t.Fatal("secondary layer replaced primary")
	}
	a.observeBlockUpdates(&packet.LevelChunk{Position: protocol.ChunkPos{-1, 1}})
	if _, ok := a.blockUpdates[pos]; ok {
		t.Fatal("replaced chunk retained stale state")
	}
	a.observeBlockUpdates(&packet.UpdateSubChunkBlocks{Blocks: []protocol.BlockChangeEntry{{BlockPos: pos, BlockRuntimeID: 7}}})
	a.observeBlockUpdates(&packet.ChangeDimension{})
	if len(a.blockUpdates) != 0 {
		t.Fatal("dimension change retained stale state")
	}
	if err := a.UseBlock(t.Context(), 0, pos, 6); err == nil {
		t.Fatal("invalid face accepted")
	}
}
