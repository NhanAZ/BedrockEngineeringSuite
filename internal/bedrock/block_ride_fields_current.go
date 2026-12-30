//go:build !bedrock2225

package bedrock

import (
	"strconv"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

func addBlockRideFields(fields map[string]any, data protocol.PassengerOfBlockData) {
	fields["block_type"] = strconv.FormatUint(data.BlockType, 10)
	fields["pack_uuid"] = data.PackUUID.String()
}
