package config

import (
	"os"
	"path"
	"strings"
	"testing"
)

// The schema URLs name the files each release publishes, so an editor that follows one gets the newest release's
// schema.
func TestTheReleasePublishesTheSchemasTheURLsName(t *testing.T) {
	text, err := os.ReadFile("../../release/goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for url, file := range map[string]string{SchemaURL: "schemas/config.schema.json", RecipeSchemaURL: "schemas/recipe.schema.json"} {
		if !strings.HasPrefix(url, "https://github.com/Aydin-ab/barn/releases/latest/download/") || path.Base(url) != path.Base(file) {
			t.Errorf("%s doesn't name the released %s", url, file)
		}
		if !strings.Contains(string(text), "- glob: internal/config/"+file+"\n") {
			t.Errorf("release/goreleaser.yaml doesn't publish internal/config/%s", file)
		}
	}
}
