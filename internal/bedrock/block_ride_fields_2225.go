//go:build bedrock2225

package bedrock

import "github.com/sandertv/gophertunnel/minecraft/protocol"

// Protocol 2225 does not carry block type or pack UUID in this structure.
func addBlockRideFields(_ map[string]any, _ protocol.PassengerOfBlockData) {}
