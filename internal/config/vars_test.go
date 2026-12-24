package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

// A recipe and the config each declare under [vars] the vars their handlers take, and each handler carries the
// names its own file declares.
func TestAFileDeclaresTheVarsItsHandlersTake(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	recipe(t, dir, "guard", "[vars]\nconfirm = { description = \"the profile to allow\" }\n[steps]\nlaunch = { shell = 'test \"$BARN_VAR_CONFIRM\" = yes' }\n[events]\n\"task.started\" = [{ shell = 'cat' }]\n")
	cfg := mustLoad(t, write(t, dir, "[vars]\nticket = { description = \"the ticket\" }\n[steps]\nprompt = { text = \"Fix $BARN_VAR_TICKET\" }\n"))
	if want := []Var{{Name: "ticket", Description: "the ticket"}}; !reflect.DeepEqual(cfg.Vars, want) {
		t.Errorf("the config's vars: %v", cfg.Vars)
	}
	if got := cfg.Steps.Get("prompt").(RecipeStep).Handlers[0].Vars; !reflect.DeepEqual(got, []string{"ticket"}) {
		t.Errorf("the config's handler: %v", got)
	}
	r, err := cfg.LoadRecipe("guard", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	if want := []Var{{Name: "confirm", Description: "the profile to allow"}}; !reflect.DeepEqual(r.Vars, want) {
		t.Errorf("the recipe's vars: %v", r.Vars)
	}
	for _, spec := range []HandlerSpec{r.Steps.Get("launch").(RecipeStep).Handlers[0], r.Events.Get("task.started").([]HandlerSpec)[0]} {
		if !reflect.DeepEqual(spec.Vars, []string{"confirm"}) {
			t.Errorf("the recipe's handler %q: %v", spec.Value, spec.Vars)
		}
	}
}

// A file can't use a var it doesn't declare, in a shell command, a prompt or a message. args keep a var's name
// as written, so they need no declaration.
func TestAnUndeclaredVarIsRefused(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	recipe(t, dir, "guard", "[vars]\nconfirm = { description = \"c\" }\n[steps]\nlaunch = { shell = 'test \"$BARN_VAR_CONFRIM\" = yes' }\n")
	_, err := mustLoad(t, write(t, dir, "")).LoadRecipe("guard", "--recipe")
	if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, `recipe guard uses $BARN_VAR_CONFRIM, which it doesn't declare under [vars] (did you mean "$BARN_VAR_CONFIRM"?)`) {
		t.Errorf("%s %s", e.Code, e.Message)
	}
	for _, text := range []string{
		"[steps]\nlaunch = { shell = 'echo \"$BARN_VAR_TICKET\"' }\n",
		"[steps]\nhandoff = { text = \"see ${BARN_VAR_TICKET}\" }\n",
		"[steps]\nprompt = { file = \"~/notes/$BARN_VAR_TICKET.md\" }\n",
		"[accounts.fake]\nwork = \"~/w\"\n[events]\n\"task.started\" = [{ prompt = \"fix $BARN_VAR_TICKET\", account = \"fake:work\" }]\n",
	} {
		_, err := LoadConfig(write(t, t.TempDir(), text), nil)
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, "the config uses $BARN_VAR_TICKET, which it doesn't declare under [vars]") {
			t.Errorf("%q: %s %s", text, e.Code, e.Message)
		}
	}
	_, err = LoadConfig(write(t, t.TempDir(), "[events]\nargs = [{ shell = 'echo \"$BARN_VAR_TICKET\"' }]\n"), nil)
	if e := code(t, err); !strings.Contains(e.Message, "the config uses $BARN_VAR_TICKET") {
		t.Errorf("an event named args: %s", e.Message)
	}
	mustLoad(t, write(t, t.TempDir(), "[steps]\nlaunch = { shell = 'echo \"$MY_BARN_VAR_X\" \"$$BARN_VAR_X\" # BARN_VAR_X' }\n"))
	mustLoad(t, write(t, t.TempDir(), "[accounts.fake]\nwork = \"~/w\"\n[harness.fake]\nargs = [\"$BARN_VAR_K\"]\n"+
		"[events]\n\"task.started\" = [{ prompt = \"p\", account = \"fake:work\", args = [\"$BARN_VAR_K\"] }]\n"))
}

// A var is declared by its name, with a description and nothing else.
func TestABadVarDeclarationIsRefused(t *testing.T) {
	testutil.Isolated(t)
	for text, want := range map[string]string{
		"[vars]\nConfirm = { description = \"c\" }\n":            "isn't a var name (lowercase letters, digits and _)",
		"[vars]\nx = \"c\"\n":                                    `vars.x must be { description = "…" }`,
		"[vars]\nx = {}\n":                                       `vars.x must be { description = "…" }`,
		"[vars]\nx = { description = 1 }\n":                      `vars.x must be { description = "…" }`,
		"[vars]\nx = { description = \"c\", default = \"y\" }\n": `vars.x must be { description = "…" }`,
		"vars = 1\n": "vars must be a table",
	} {
		dir := t.TempDir()
		recipe(t, dir, "r", text)
		_, err := mustLoad(t, write(t, dir, "")).LoadRecipe("r", "--recipe")
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) {
			t.Errorf("recipe %q: %s %s", text, e.Code, e.Message)
		}
		_, err = LoadConfig(write(t, t.TempDir(), text), nil)
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) {
			t.Errorf("config %q: %s %s", text, e.Code, e.Message)
		}
	}
}
