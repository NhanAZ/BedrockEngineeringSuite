package worldsave

import "bytes"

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
