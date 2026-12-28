package lifecycle

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/model"
)

// A message is the launched session's prompt; an empty one is Barn's default, on start and on a switch.
func TestMessagesReachTheSession(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nstart_message = { skill = \"/work\", text = \"on $BARN_TASK\" }\ncontinue_message = { skill = \"/resume\" }\n", nil)
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, true))
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", true, nil))
	eqList(t, strs(f.session("f0001").Get("prompts")), []string{"/work on fix-auth"})
	eqList(t, strs(f.session("f0002").Get("prompts")), []string{"/resume"})
}

func TestEmptyMessagesAreBarnsDefault(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nstart_message = { text = \" \" }\ncontinue_message = { text = \"\" }\n", nil)
	task := must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, true))
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", true, nil))
	eqList(t, strs(f.session("f0001").Get("prompts")), []string{strings.ReplaceAll(DefaultPrompt, "$BARN_TASK_PATH", task.Path)})
	eqList(t, strs(f.session("f0002").Get("prompts")), []string{strings.ReplaceAll(DefaultHandoff, "$BARN_TASK_PATH", task.Path)})
}

func TestAMissingMessageFileRollsBack(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nstart_message = { file = \"/nope/m.md\" }\n", nil)
	_, err := Start(b, "fix-auth", "", "", nil, true)
	eq(t, code(t, err, "E009").Message, "step start_message failed: can't read /nope/m.md: no such file or directory")
	eq(t, find(t, b, "fix-auth").Status, model.Todo)
}

// A ${NAME} in a message's file path is a variable, as $NAME is, beside Barn's values: on start and on a
// switch, in the config and in a recipe.
func TestMessageFilePathVariables(t *testing.T) {
	for _, path := range []string{
		"$NOTES/fix-auth/m.md", "${NOTES}/fix-auth/m.md", "${NOTES}/$BARN_TASK/m.md", "${NOTES}/{x}.md", "${NOTES}/${task}/m.md",
	} {
		for _, inRecipe := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s recipe=%v", path, inRecipe), func(t *testing.T) {
				f := newFixture(t)
				t.Setenv("NOTES", filepath.Join(f.tmp, "notes"))
				t.Setenv("task", "from-env")
				for _, name := range []string{"fix-auth/m.md", "from-env/m.md", "{x}.md"} {
					file := filepath.Join(f.tmp, "notes", name)
					if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(file, []byte(name), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want := "fix-auth/m.md"
				switch path {
				case "${NOTES}/{x}.md":
					want = "{x}.md"
				case "${NOTES}/${task}/m.md":
					want = "from-env/m.md"
				}
				steps := "[steps]\nstart_message = { file = \"" + path + "\" }\ncontinue_message = { file = \"" + path + "\" }\n"
				var b *app.Barn
				if inRecipe {
					f.recipe("r", steps)
					b = f.withDefaults(`["r"]`, "", nil, true)
				} else {
					b = f.make(steps, nil)
				}
				must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, true))
				must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", true, nil))
				eqList(t, strs(f.session("f0001").Get("prompts")), []string{want})
				eqList(t, strs(f.session("f0002").Get("prompts")), []string{want})
			})
		}
	}
}
