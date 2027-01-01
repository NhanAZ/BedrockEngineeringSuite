package main

// Tool output schemas describe the stable fields. Observed server data remains
// open so future packet and plugin fields can be preserved.
func golemToolOutputSchema(name string) map[string]any {
	str := map[string]any{"type": "string"}
	integer := map[string]any{"type": "integer"}
	boolean := map[string]any{"type": "boolean"}
	object := map[string]any{"type": "object"}
	profile := map[string]any{
		"type": "object", "required": []string{"profile_id", "game_version", "protocol"},
		"properties": map[string]any{"profile_id": str, "game_version": str, "protocol": integer,
			"runtime_id": str, "decoder_revision": str},
	}
	result := func(properties map[string]any, required ...string) map[string]any {
		return map[string]any{"type": "object", "properties": properties, "required": required}
	}
	switch name {
	case "bds_list_builds":
		return result(map[string]any{"schema": map[string]any{"const": bdsContract},
			"builds": map[string]any{"type": "array", "items": object}}, "schema", "builds")
	case "bds_list_instances":
		return result(map[string]any{"schema": map[string]any{"const": bdsContract},
			"instances": map[string]any{"type": "array", "items": object}}, "schema", "instances")
	case "bds_create_instance":
		return result(map[string]any{"schema": map[string]any{"const": bdsContract}, "instance": object}, "schema", "instance")
	case "bds_start_instance", "bds_stop_instance":
		return result(map[string]any{"schema": map[string]any{"const": bdsContract}, "name": str, "state": str}, "schema", "name", "state")
	case "bds_gametest":
		return result(map[string]any{"schema": map[string]any{"const": bdsContract}, "name": str, "sent": boolean}, "schema", "name", "sent")
	case "bds_log_tail":
		return result(map[string]any{"schema": map[string]any{"const": bdsContract}, "name": str,
			"tail": str, "truncated": boolean}, "schema", "name", "tail", "truncated")
	case "agent_contract":
		return result(map[string]any{"schema": map[string]any{"const": mcpContract},
			"supported_versions": map[string]any{"type": "array", "items": str}, "mode": str,
			"limits": object, "authentication": object, "cancellation": str, "bedrock_profile": profile, "bds_schema": str},
			"schema", "supported_versions", "mode", "limits", "cancellation")
	case "connect_server":
		return result(map[string]any{"spawned": boolean, "transport": str, "authenticated": boolean,
			"bedrock_profile": profile}, "spawned", "transport", "authenticated", "bedrock_profile")
	case "packet_find", "packet_wait", "packet_failures":
		return result(map[string]any{"capture_id": str, "status": str,
			"events":     map[string]any{"type": "array", "items": object},
			"next_after": integer, "limit_reached": boolean}, "capture_id", "status", "events", "next_after", "limit_reached")
	case "simulate":
		return result(map[string]any{"schema": str, "boot": str, "transport_id": str, "id": str,
			"ok": boolean, "tick": integer, "result": map[string]any{}}, "schema", "boot", "transport_id", "id", "ok", "tick")
	default:
		return object
	}
}
