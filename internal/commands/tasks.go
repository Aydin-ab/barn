package commands

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/lifecycle"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/store"
)

// jsonable is meta as JSON holds it: dates as YYYY-MM-DD, every key a string.
func jsonable(value any) any {
	switch v := value.(type) {
	case model.Date:
		return v.IsoFormat()
	case time.Time:
		return model.IsoFormat(v)
	case *model.Dict:
		out := model.NewDict()
		for _, item := range v.Items() {
			out.Set(model.PyStr(item.Key), jsonable(item.Value))
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = jsonable(x)
		}
		return out
	}
	return value
}

func parseDate(text string) (model.Date, bool) {
	if len(text) != 10 && len(text) != 8 {
		return model.Date{}, false
	}
	t, err := model.FromIsoFormat(text)
	if err != nil || (len(text) == 10 && t.Hour() != 0) {
		return model.Date{}, false
	}
	return model.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}, true
}

func New(args *Args) (int, error) {
	var due model.Date
	if args.Due != "" {
		var ok bool
		if due, ok = parseDate(args.Due); !ok {
			return 1, errs.New("E011", args.Name, fmt.Sprintf("TASK.md: due '%s' isn't a date (YYYY-MM-DD)", args.Due))
		}
	}
	barn, err := loadStarts(args)
	if err != nil {
		return 1, err
	}
	picks(barn, args)
	if args.Start && len(args.HarnessArgs) > 0 {
		if err := lifecycle.CheckArgs(startsOn(args, barn.Config), args.HarnessArgs); err != nil {
			return 1, err
		}
	}
	task, err := lifecycle.New(barn, args.Name, args.Text, args.Link, args.Type, args.Priority, due)
	if err != nil {
		return 1, err
	}
	if task == nil {
		if args.Start {
			errs.Warn(fmt.Sprintf("%s isn't started: its intake is still running; barn start %s once it has written TASK.md", args.Name, args.Name))
		}
		data := model.NewDict("task", nil, "intake", "running")
		return Reply(args, data, fmt.Sprintf("Intake is running for %s.", args.Name)), nil
	}
	problems, err := barn.Store.Validate(task)
	if err != nil {
		return 1, err
	}
	for _, p := range problems {
		if p.Level == "warning" {
			errs.Warn(fmt.Sprintf("%s: %s", task.Name, p.Message))
		} else {
			errs.Warn(fmt.Sprintf("%s: %s: %s", task.Name, p.Level, p.Message))
		}
	}
	created := fmt.Sprintf("Created %s.", task.Name)
	if task.Name != args.Name {
		base := lifecycle.NameFrom(args.Name)
		if base != "" && base != task.Name {
			created = fmt.Sprintf("Created %s (%s is taken).", task.Name, base)
		}
	}
	if !args.Start {
		return Reply(args, model.NewDict("task", task.ToJSON()), created), nil
	}
	if !args.JSON {
		fmt.Fprintln(args.Stdout, created)
	}
	task, text, err := start(args, barn, task.Name)
	if err != nil {
		return 1, err
	}
	return Reply(args, model.NewDict("task", task.ToJSON()), text), nil
}

// startsOn is the account new --start will launch on, so that bad args are refused before the task is made; ""
// when a choose handler, in the config or a listed or picked recipe, could pick another.
func startsOn(args *Args, cfg *config.Config) string {
	if args.Account != "" {
		return args.Account
	}
	chooses := func(steps *model.Dict) bool {
		step, _ := steps.Get("choose").(config.RecipeStep)
		return len(step.Handlers) > 0
	}
	if chooses(cfg.Steps) {
		return ""
	}
	for _, name := range slices.Concat(cfg.Recipes, args.Recipes) {
		tree, err := cfg.Tree(name, "recipes")
		if err != nil {
			return ""
		}
		for _, n := range tree.Order() {
			if chooses(n.Recipe.Steps) {
				return ""
			}
		}
	}
	return cfg.DefaultOn
}

// pickedStatuses are the statuses --status and --all pick, for list and validate: to do and in progress
// without them.
func pickedStatuses(args *Args) []model.Status {
	switch {
	case args.Status != "":
		return []model.Status{model.Status(args.Status)}
	case args.All:
		return model.Statuses
	}
	return []model.Status{model.Todo, model.InProgress}
}

func List(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	tasks, err := barn.Store.List(pickedStatuses(args))
	if err != nil {
		return 1, err
	}
	items := []any{}
	var rows [][]string
	for _, t := range tasks {
		waiting, err := barn.Store.WaitingOn(t)
		if err != nil {
			return 1, err
		}
		missing, err := barn.Store.Missing(t)
		if err != nil {
			return 1, err
		}
		item := t.ToJSON()
		item.Set("waiting_on", waiting)
		item.Set("missing", missing)
		items = append(items, item)
		rows = append(rows, []string{t.Name, t.Status.Label(), t.Priority(), dateCell(t.Due()), strings.Join(render.MarkMissing(waiting, missing), ", ")})
	}
	data := model.NewDict("tasks", items)
	if len(tasks) == 0 {
		return Reply(args, data, "No tasks."), nil
	}
	return ReplyTable(args, data, render.StyledTable([]string{"Task", "Status", "Priority", "Due", "Waiting on"}, rows, args.Styled != nil)), nil
}

func dateCell(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case model.Date:
		return v.IsoFormat()
	}
	return model.PyStr(value)
}

func Show(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	task, err := barn.Store.Find(args.Task)
	if err != nil {
		return 1, err
	}
	sessions := []any{}
	for _, ref := range task.State.Sessions {
		sessions = append(sessions, ref.ToDict())
	}
	applied, err := barn.TaskRecipes(task)
	if err != nil {
		var e *errs.Error
		if !errors.As(err, &e) {
			return 1, err
		}
		errs.Warn(fmt.Sprintf("%s %s", e.Code, e.Message))
	}
	recipes := []any{}
	for _, a := range applied {
		recipes = append(recipes, model.NewDict("name", a.Name, "reason", a.Reason))
	}
	data := model.NewDict(
		"task", task.ToJSON(),
		"meta", jsonable(task.Meta),
		"body", task.Body,
		"sessions", sessions,
		"recipes", recipes,
	)
	return Reply(args, data, showText(task, applied)), nil
}

// recipesCell is the recipes in effect, each with its reason: worktree (match: repo), quick (picked).
func recipesCell(applied []config.AppliedRecipe) string {
	parts := make([]string, len(applied))
	for i, a := range applied {
		parts[i] = a.Name + " (" + a.Reason + ")"
	}
	return strings.Join(parts, ", ")
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func showText(task *model.Task, applied []config.AppliedRecipe) string {
	state := task.State
	folder := state.Folder
	if folder == "" {
		folder = task.FolderKey()
	}
	if folder == "" || !isDir(folder) {
		folder = task.Path
	}
	rows := [][2]string{{"Task", task.Name}, {"Status", task.Status.Label()}, {"Account", state.On}, {"Folder", render.Tilde(folder)}}
	switch {
	case !state.StartedAt.IsZero() && !state.FinishedAt.IsZero():
		rows = append(rows, [2]string{"Ran", render.Duration(state.FinishedAt.Sub(state.StartedAt))})
	case !state.StartedAt.IsZero():
		rows = append(rows, [2]string{"Since", render.Duration(clock.Now().Sub(state.StartedAt))})
	}
	if len(applied) > 0 {
		rows = append(rows, [2]string{"Recipes", recipesCell(applied)})
	}
	var sessions [][]string
	for _, ref := range state.Sessions {
		sessions = append(sessions, sessionCells(ref))
	}
	if len(sessions) > 0 {
		table := strings.Split(render.Table(sessions[0], sessions[1:]), "\n")
		rows = append(rows, [2]string{"Sessions", table[0]})
		for _, line := range table[1:] {
			rows = append(rows, [2]string{"", line})
		}
	}
	const width = len("Sessions  ")
	lines := make([]string, len(rows))
	for i, r := range rows {
		lines[i] = strings.TrimRight(r[0]+strings.Repeat(" ", width-len(r[0]))+r[1], " ")
	}
	text := ""
	if b, err := os.ReadFile(filepath.Join(task.Path, store.TaskFile)); err == nil {
		text = run.DecodeReplace(b)
	}
	return strings.Join(lines, "\n") + "\n\n" + strings.TrimRight(text, "\n")
}

// sessionCells is a session as barn show lists it: when it started, where, and its id cut to six characters.
func sessionCells(ref model.SessionRef) []string {
	started := "unknown"
	if !ref.StartedAt.IsZero() {
		started = ref.StartedAt.Format("2006-01-02 15:04")
	}
	id := ref.ID
	if r := []rune(id); len(r) > 7 {
		id = string(r[:6]) + "…"
	}
	return []string{started, ref.On(), id, ref.Ended}
}

func Cd(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	task, err := barn.Store.Find(args.Task)
	if err != nil {
		return 1, err
	}
	return Reply(args, model.NewDict("path", task.Path), task.Path), nil
}

// tasksIn is every task folder in statuses, or in the whole store when it's nil, loaded and sorted by name.
func tasksIn(s *store.TaskStore, statuses []model.Status) ([]*model.Task, error) {
	paths, err := s.Folders(statuses)
	if err != nil {
		return nil, err
	}
	var tasks []*model.Task
	for _, path := range paths {
		tasks = append(tasks, s.Load(path))
	}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].Name < tasks[j].Name })
	return tasks, nil
}

// statusList is statuses as text: to do, in progress and done.
func statusList(statuses []model.Status) string {
	labels := make([]string, len(statuses))
	for i, s := range statuses {
		labels[i] = s.Label()
	}
	return andList(labels)
}

// andList is items as text: a, b and c.
func andList(items []string) string {
	last := len(items) - 1
	if last <= 0 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:last], ", ") + " and " + items[last]
}

func Validate(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	var tasks []*model.Task
	if args.Task != "" {
		task, err := barn.Store.FindExact(args.Task)
		if err != nil {
			task, err = barn.Store.Find(args.Task)
		}
		if err != nil {
			return 1, err
		}
		tasks = []*model.Task{task}
	} else if tasks, err = tasksIn(barn.Store, pickedStatuses(args)); err != nil {
		return 1, err
	}
	results := []any{}
	var lines []string
	failed := false
	for _, t := range tasks {
		found, err := barn.Store.Validate(t)
		if err != nil {
			return 1, err
		}
		problems := []any{}
		for _, p := range found {
			problems = append(problems, model.NewDict("level", p.Level, "message", p.Message))
			lines = append(lines, fmt.Sprintf("%s: %s: %s", t.Name, p.Level, p.Message))
			failed = failed || p.Level == "error"
		}
		results = append(results, model.NewDict("task", t.Name, "problems", problems))
	}
	text := strings.Join(lines, "\n")
	switch {
	case text != "":
	case args.Task != "":
		text = tasks[0].Name + " is valid."
	default:
		text = "All tasks in " + statusList(pickedStatuses(args)) + " are valid."
	}
	Reply(args, model.NewDict("results", results), text)
	if failed {
		return 1, nil
	}
	return 0, nil
}

func Rm(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	found, err := barn.Store.FindExact(args.Task)
	if err != nil {
		return 1, err
	}
	data := model.NewDict("task", found.ToJSON())
	task, err := lifecycle.Remove(barn, args.Task, args.Force)
	if err != nil {
		return 1, err
	}
	return Reply(args, data, fmt.Sprintf("Removed %s.", task.Name)), nil
}
