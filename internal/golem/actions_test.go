package golem

import (
	"encoding/json"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

func TestCommonActionSchema(t *testing.T) {
	valid := []Request{
		{Op: "spawn", Args: map[string]any{"name": "Scout", "seed": 42}},
		{Op: "move", Player: "Scout", Args: map[string]any{"x": 1, "y": 2, "z": 3, "speed": 2}},
		{Op: "chat", Player: "Scout", Args: map[string]any{"message": "hello"}},
		{Op: "command", Player: "Scout", Args: map[string]any{"command": "list"}},
		{Op: "inventory", Player: "Scout"},
		{Op: "attributes", Player: "Scout"},
		{Op: "effects", Player: "Scout"},
		{Op: "entityLinks", Player: "Scout"},
		{Op: "setSlot", Player: "Scout", Args: map[string]any{"slot": 0, "item": "stone"}},
		{Op: "quit", Player: "Scout"},
		{Op: "reset"},
	}
	for _, request := range valid {
		if err := ValidateAction(request); err != nil {
			t.Errorf("%s: %v", request.Op, err)
		}
	}
	invalid := []Request{
		{Op: "spawn"},
		{Op: "move", Player: "Scout", Args: map[string]any{"x": 1, "z": 3}},
		{Op: "move", Player: "Scout", Args: map[string]any{"x": 1, "y": 2, "z": 3, "speed": 0}},
		{Op: "chat", Args: map[string]any{"message": "hello"}},
		{Op: "command", Player: "Scout", Args: map[string]any{"command": 1}},
		{Op: "setSlot", Player: "Scout", Args: map[string]any{"slot": -1, "item": "stone"}},
		{Op: "inventory", Player: "Scout", Args: map[string]any{"unexpected": true}},
		{Op: "unknown", Player: "Scout"},
	}
	for _, request := range invalid {
		if err := ValidateAction(request); err == nil {
			t.Errorf("accepted invalid request: %+v", request)
		}
	}
	copy := ActionSchema()
	copy[0] = '!'
	if !json.Valid(ActionSchema()) {
		t.Fatal("caller modified embedded schema")
	}
}

func TestObservationSchemas(t *testing.T) {
	var schema jsonschema.Schema
	if err := json.Unmarshal(ActionSchema(), &schema); err != nil || schema.ID != ActionSchemaID {
		t.Fatalf("invalid schema identity: %v", err)
	}
	cases := []struct {
		name  string
		value map[string]any
	}{
		{"attribute", map[string]any{"name": "minecraft:health", "min": 0, "max": 20, "value": 10}},
		{"effect", map[string]any{"type": 1, "amplifier": 0, "duration_ticks": -1, "particles": true}},
		{"entityLink", map[string]any{"ridden_unique_id": "9223372036854775807", "rider_unique_id": "-1", "type": 1}},
		{"inventory", map[string]any{"size": 0, "contents": []any{}}},
		{"inventory", map[string]any{"size": 0, "contents": map[string]any{}}},
	}
	for _, tc := range cases {
		projection := &jsonschema.Schema{Ref: "#/$defs/" + tc.name, Defs: schema.Defs}
		resolved, err := projection.Resolve(nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := resolved.Validate(tc.value); err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}
