package config

import _ "embed"

// Schema and RecipeSchema are the JSON Schemas of config.toml and recipe.toml, for editors. They say no to the
// keys and types that the loader refuses; the loader alone checks the rest, such as $BARN_ names.
var (
	//go:embed schemas/config.schema.json
	Schema string
	//go:embed schemas/recipe.schema.json
	RecipeSchema string
)

// SchemaFile and RecipeSchemaFile are the files barn init writes the schemas to, next to the config.
const (
	SchemaFile       = "config.schema.json"
	RecipeSchemaFile = "recipe.schema.json"
)
