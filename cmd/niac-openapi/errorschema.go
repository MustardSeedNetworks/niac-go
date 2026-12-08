package main

import (
	"encoding/json"
	"fmt"

	"github.com/invopop/jsonschema"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
)

// errorSchema renders apierr.Body — the body every failed request answers
// with (foundation ADR 0006) — as an OpenAPI schema object. Reflecting the Go
// type is the point: a hand-written schema drifts from what the daemon sends.
func errorSchema() (map[string]any, error) {
	reflector := &jsonschema.Reflector{
		ExpandedStruct:            true,
		DoNotReference:            true,
		AllowAdditionalProperties: true,
	}
	schema := reflector.Reflect(&apierr.Body{})

	// Round-trip through JSON so the result is plain maps: OpenAPI 3.0 shares
	// JSON Schema's object vocabulary, and yaml.Marshal needs a value it can
	// walk rather than the reflector's ordered-map types.
	data, err := json.Marshal(schema)
	if err != nil {
		return nil, fmt.Errorf("marshalling the error schema: %w", err)
	}
	var out map[string]any
	if unmarshalErr := json.Unmarshal(data, &out); unmarshalErr != nil {
		return nil, fmt.Errorf("unmarshalling the error schema: %w", unmarshalErr)
	}
	// $schema and $id describe the JSON Schema document, not the type; an
	// OpenAPI components entry carries neither.
	delete(out, "$schema")
	delete(out, "$id")
	return out, nil
}
