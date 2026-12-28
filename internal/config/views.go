package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
)

// ViewFile is the file in a view's folder. ViewsFolder is the folder in a cookbook that holds its views, as
// views_dir does next to the config.
const (
	ViewFile    = "view.toml"
	ViewsFolder = "views"
)

// DefaultViewInterval is how often barn status --live redraws, in seconds, when the view doesn't say.
const DefaultViewInterval = 30.0

// View is a view as loaded: Shell prints a dashboard from the JSON on its stdin, every Interval seconds while
// barn status is live. Inputs are its [inputs], each with its value, as a recipe's are.
type View struct {
	Name        string
	Dir         string
	Description string
	Shell       string
	Interval    float64
	Inputs      []RecipeInput
}

var viewKeys = []string{"description", "shell", "interval", "inputs"}

// viewDir is the folder of the view name: <views_dir>/<name>, or <cookbooks_dir>/<cookbook>/views/<view>.
func (c *Config) viewDir(name string) string {
	if book, v, ok := strings.Cut(name, "/"); ok {
		return filepath.Join(c.CookbooksDir, book, ViewsFolder, v)
	}
	return filepath.Join(c.ViewsDir, name)
}

// LoadView reads the view.toml of the view name, own or <cookbook>/<view>, once per Config. A missing folder is
// E005 naming from, where the name came from. A bad view.toml is E005 in that file.
func (c *Config) LoadView(name, from string) (*View, error) {
	if v, ok := c.views[name]; ok {
		return v, nil
	}
	if !validName(name) {
		return nil, errs.New("E005", fmt.Sprintf("%s isn't a view name (lowercase letters, digits and -), in %s", Repr(name), from), c.Path)
	}
	dir := c.viewDir(name)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, errs.New("E005", fmt.Sprintf("unknown view %s%s in %s: no folder %s", Repr(name),
			errs.DidYouMean(name, c.FoundViews()), from, dir), c.Path)
	}
	values, _ := c.viewValues.Get(name).(*model.Dict)
	v, err := readView(name, dir, values, c.env)
	if err != nil {
		return nil, err
	}
	if err := undeclaredViewValue(v, values); err != nil {
		return nil, errs.New("E005", message(err), c.Path)
	}
	if c.views == nil {
		c.views = map[string]*View{}
	}
	c.views[name] = v
	return v, nil
}

func readView(name, dir string, values *model.Dict, env map[string]string) (*View, error) {
	path := filepath.Join(dir, ViewFile)
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, errs.New("E005", "view "+name+" has no "+ViewFile, path)
	case err != nil:
		return nil, errs.New("E005", "can't read it: "+osMessage(err, path), path)
	case !utf8.Valid(data):
		return nil, errs.New("E005", "can't read it: "+decodeMessage(data), path)
	}
	raw, err := decodeTOML(string(data))
	if err != nil {
		return nil, errs.New("E005", "bad TOML: "+err.Error(), path)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	v, err := buildView(name, abs, raw, values, env)
	if err != nil {
		return nil, errs.New("E005", "view "+name+": "+message(err), path)
	}
	for _, m := range inputRef.FindAllStringSubmatch(v.Shell, -1) {
		if !declares(v.Inputs, strings.ToLower(m[1])) {
			return nil, errs.New("E005", fmt.Sprintf("view %s uses $%s, which it doesn't declare under [inputs]%s", name, m[0],
				errs.DidYouMean("$"+m[0], inputRefs(v.Inputs))), path)
		}
	}
	return v, nil
}

func buildView(name, dir string, raw, values *model.Dict, env map[string]string) (*View, error) {
	for _, key := range raw.Keys() {
		if !contains(viewKeys, fmt.Sprint(key)) {
			return nil, problem(fmt.Sprintf("unknown key %s%s; a view has description, shell, interval and inputs",
				Repr(key), errs.DidYouMean(fmt.Sprint(key), viewKeys)))
		}
	}
	v := &View{Name: name, Dir: dir, Interval: DefaultViewInterval}
	if x, ok := raw.Lookup("description"); ok {
		s, isStr := x.(string)
		if !isStr {
			return nil, problem("description must be a string")
		}
		v.Description = s
	}
	if shell, ok := raw.Get("shell").(string); ok && strings.TrimSpace(shell) != "" {
		v.Shell = shell
	} else {
		return nil, problem("shell must be the command that prints the view")
	}
	if x, ok := raw.Lookup("interval"); ok {
		seconds, err := ParseDuration(x)
		if err != nil {
			return nil, problem("interval: " + err.Error())
		}
		v.Interval = seconds
	}
	var err error
	if v.Inputs, err = inputs(raw, values, env); err != nil {
		return nil, err
	}
	return v, nil
}

// undeclaredViewValue refuses a key of the config's table for v that v doesn't declare.
func undeclaredViewValue(v *View, values *model.Dict) error {
	var names []string
	for _, in := range v.Inputs {
		names = append(names, in.Name)
	}
	for _, k := range values.Keys() {
		key := fmt.Sprint(k)
		if slices.Contains(names, key) {
			continue
		}
		inputs := "it has no inputs"
		if len(names) > 0 {
			inputs = "its inputs are " + strings.Join(names, ", ")
		}
		return problem(fmt.Sprintf("[view.%s] sets %s%s, which view %s doesn't declare in [inputs]; %s",
			Repr(v.Name), Repr(key), errs.DidYouMean(key, names), v.Name, inputs))
	}
	return nil
}

// MissingViewInput is E005 for the first input of v that has no value.
func (c *Config) MissingViewInput(v *View) error {
	for _, in := range v.Inputs {
		if in.Source == "missing" {
			return errs.New("E005", fmt.Sprintf("view %s needs input %s (%s): add  %s = \"…\"  under [view.%s] in your config",
				v.Name, Repr(in.Name), in.Description, in.Name, Repr(v.Name)), c.Path)
		}
	}
	return nil
}

// FoundViews are the views there are: the folders in views_dir that can be views, sorted, then each cookbook's,
// as <cookbook>/<view>, sorted.
func (c *Config) FoundViews() []string {
	out := folders(c.ViewsDir)
	for _, book := range c.Cookbooks() {
		for _, v := range c.CookbookViews(book) {
			out = append(out, book+"/"+v)
		}
	}
	return out
}

// CookbookViews are the views of the cookbook book, without its name: the folders in its views/ that hold a
// view.toml, sorted.
func (c *Config) CookbookViews(book string) []string {
	views := filepath.Join(c.CookbooksDir, book, ViewsFolder)
	var out []string
	for _, v := range folders(views) {
		if isFile(filepath.Join(views, v, ViewFile)) {
			out = append(out, v)
		}
	}
	return out
}

func viewsDir(raw *model.Dict, path string, env map[string]string) (string, error) {
	v, ok := raw.Lookup("views_dir")
	if !ok {
		return filepath.Join(filepath.Dir(path), "views"), nil
	}
	s, isStr := v.(string)
	if !isStr || s == "" {
		return "", problem("views_dir must be a folder path")
	}
	if s = expandPath(s, env); !filepath.IsAbs(s) {
		s = filepath.Join(filepath.Dir(path), s)
	}
	return s, nil
}

func defaultView(raw *model.Dict) (string, error) {
	v, ok := raw.Lookup("default_view")
	if !ok {
		return "", nil
	}
	name, isStr := v.(string)
	if !isStr {
		return "", problem(`default_view must be a view name, such as "focus"`)
	}
	if !validName(name) {
		return "", problem(fmt.Sprintf("default_view: %s isn't a view name (lowercase letters, digits and -)", Repr(name)))
	}
	return name, nil
}
