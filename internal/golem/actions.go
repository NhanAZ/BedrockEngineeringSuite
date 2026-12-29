package golem

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
)

// ActionSchemaID identifies the common simulation request schema.
const ActionSchemaID = "urn:bedrock-engineering-suite:golem:actions:1"

//go:embed action-schema.json
var actionSchema []byte

// ActionSchema returns the JSON Schema shipped with the companion plugin.
// Adapter capabilities still determine which actions may be executed.
func ActionSchema() json.RawMessage {
	return append(json.RawMessage(nil), actionSchema...)
}

var resolveActionSchema = sync.OnceValues(func() (*jsonschema.Resolved, error) {
	var schema jsonschema.Schema
	if err := json.Unmarshal(actionSchema, &schema); err != nil {
		return nil, err
	}
	return schema.Resolve(nil)
})

// ValidateAction checks a common action request. Other adapter-specific
// operations can still be sent through Call and validated by the adapter.
func ValidateAction(request Request) error {
	schema, err := resolveActionSchema()
	if err != nil {
		return fmt.Errorf("resolve Golem action schema: %w", err)
	}
	data, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("encode Golem action: %w", err)
	}
	var instance any
	if err := json.Unmarshal(data, &instance); err != nil {
		return fmt.Errorf("decode Golem action: %w", err)
	}
	if err := schema.Validate(instance); err != nil {
		return fmt.Errorf("invalid common Golem action: %w", err)
	}
	return nil
}
