package worldsave

import (
	"bytes"
	"encoding/binary"
)

// Address identifies a chunk or subchunk from a documented database key.
type Address struct {
	X         int32 `json:"x"`
	Z         int32 `json:"z"`
	Dimension int32 `json:"dimension"`
	SectionY  *int8 `json:"section_y,omitempty"`
}

func recordAddress(kind string, key []byte) *Address {
	var coordinates []byte
	switch kind {
	case "actor_digest":
		coordinates = key[4:]
	case "subchunk":
		coordinates = key[:len(key)-2]
	case "chunk_version", "biomes_3d", "biomes_2d", "block_entities", "legacy_entities", "scheduled_ticks", "finalisation", "checksums", "legacy_states":
		coordinates = key[:len(key)-1]
	default:
		return nil
	}
	a := &Address{X: int32(binary.LittleEndian.Uint32(coordinates)), Z: int32(binary.LittleEndian.Uint32(coordinates[4:]))} // #nosec G115 -- Preserve signed coordinate bits.
	if len(coordinates) == 12 {
		a.Dimension = int32(binary.LittleEndian.Uint32(coordinates[8:]))
	} // #nosec G115 -- Preserve signed dimension bits.
	if kind == "subchunk" {
		y := int8(key[len(key)-1])
		a.SectionY = &y
	} // #nosec G115 -- Preserve signed section bits.
	return a
}

// recordType recognises documented key shapes only. Values remain opaque.
func recordType(key []byte) string {
	if bytes.HasPrefix(key, []byte("actorprefix")) && len(key) == len("actorprefix")+8 {
		return "actor"
	}
	if bytes.HasPrefix(key, []byte("digp")) && (len(key) == 12 || len(key) == 16) {
		return "actor_digest"
	}
	switch string(key) {
	case "~local_player", "Overworld", "BiomeData", "scoreboard", "mobevents", "AutonomousEntities":
		return "world_metadata"
	}
	for _, prefix := range []int{8, 12} {
		if len(key) == prefix+2 && key[prefix] == '/' {
			return "subchunk"
		}
		if len(key) != prefix+1 {
			continue
		}
		switch key[prefix] {
		case ',', 'v':
			return "chunk_version"
		case '+':
			return "biomes_3d"
		case '-':
			return "biomes_2d"
		case '1':
			return "block_entities"
		case '2':
			return "legacy_entities"
		case '3':
			return "scheduled_ticks"
		case '6':
			return "finalisation"
		case ';':
			return "checksums"
		case '|':
			return "legacy_states"
		}
	}
	return ""
}
