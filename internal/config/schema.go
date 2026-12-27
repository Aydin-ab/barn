package config

import _ "embed"

// Schema and RecipeSchema are the JSON Schemas of config.toml and recipe.toml, which each release publishes for
// editors. They say no to the keys and types that the loader refuses; the loader alone checks the rest, such as
// $BARN_ names.
var (
	//go:embed schemas/config.schema.json
	Schema string
	//go:embed schemas/recipe.schema.json
	RecipeSchema string
)

// SchemaURL and RecipeSchemaURL are the schemas the newest release publishes, for a file's #:schema line.
const (
	SchemaURL       = "https://github.com/Aydin-ab/barn/releases/latest/download/config.schema.json"
	RecipeSchemaURL = "https://github.com/Aydin-ab/barn/releases/latest/download/recipe.schema.json"
)
