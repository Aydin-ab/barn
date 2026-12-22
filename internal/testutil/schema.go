package testutil

import (
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Schema compiles a JSON Schema into a check of one JSON document: nil when it's valid.
func Schema(schema string) (func(document string) error, error) {
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("schema.json", doc); err != nil {
		return nil, err
	}
	compiled, err := c.Compile("schema.json")
	if err != nil {
		return nil, err
	}
	return func(document string) error {
		value, err := jsonschema.UnmarshalJSON(strings.NewReader(document))
		if err != nil {
			return err
		}
		return compiled.Validate(value)
	}, nil
}
