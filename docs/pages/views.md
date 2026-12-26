# Make your own dashboard

Make your own dashboard when Barn's [board](tasks.md#view-the-dashboard) doesn't show what you care about, such as your own `priority` key. A view is a script that reads your tasks and accounts as JSON and prints what you want to see.

Barn runs it in place of its own board.

## Make a view

### 1. Make its folder

Each view is a folder in your [views folder](reference/files.md#your-views-folder):

```sh
mkdir -p ~/.config/barn/views/focus
```

### 2. Write its `view.toml`

```toml
description = "What's running, and what's next by priority"
shell = "./focus.sh"
```

`shell` runs in the view's folder.

### 3. Write the script

It reads [the JSON](reference/config/views.md#what-a-view-reads) on stdin and prints the dashboard. This one uses `jq`:

```sh
#!/bin/sh
jq -r '
  def rank: {"high": 0, "low": 2}[.frontmatter.priority // ""] // 1;
  "Running",
  (.tasks[] | select(.status == "in_progress") | "  \(.name)  on \(.account)"),
  "",
  "Next",
  (.tasks | map(select(.status == "todo")) | sort_by(rank)[] | "  " + ([.name, .frontmatter.priority // empty] | join("  ")))
'
```

To see the JSON it reads, set `shell = "jq ."` and show the view.

### 4. Show it

Make the script executable, then show the view:

```sh
chmod +x ~/.config/barn/views/focus/focus.sh
barn status --view focus
```

```text
Running
  add-dark-mode  on claude-code:personal
  fix-login  on claude-code:work

Next
  speed-up-search  high
  publish-api-docs
  write-changelog  low
```

If the script fails, Barn says why and shows its own board instead:

```text
barn: warning: view focus failed: exit 126: sh: ./focus.sh: Permission denied
```

## Show it every time

Name it in your config, and `barn` shows it:

```toml
default_view = "focus"
```

`barn status --view` still shows another view for one run.

## Keep it on screen

Add `--live` to redraw it whenever it changes, until you press Ctrl-C:

```sh
barn status --live
```

It checks every 30 seconds. Set `interval` in its `view.toml` to change that, or use `--interval` for one run:

```sh
barn status --interval 10s
```

Each check reuses the accounts' last [usage reads](explanation/usage-and-limits.md#how-usage-is-read), so watching costs no more usage than running `barn`.

To watch several views at once, run each in its own terminal pane:

```sh
tmux split-window -h 'barn status --view team --live'
```

## Give it inputs

A view takes [inputs](reference/config/recipes.md#inputs) as a recipe does. Declare each one in its `view.toml`:

```toml
description = "One person's tasks"
shell = "./mine.sh"

[inputs]
owner = { description = "whose tasks to show" }
```

Its script reads the value as `$BARN_INPUT_OWNER`:

```sh
#!/bin/sh
jq -r --arg owner "$BARN_INPUT_OWNER" '.tasks[] | select(.frontmatter.owner == $owner) | .name'
```

Set the value in your config:

```toml
[view.mine]
owner = "sam"
```

Until you do, Barn refuses the view and says how to fix it:

```text
barn: E005 config: view mine needs input "owner" (whose tasks to show): add  owner = "…"  under [view."mine"] in your config (in ~/.config/barn/config.toml)
```

## Share it in a cookbook

Put the view in a `views/` folder in [your cookbook](cookbooks.md#write-a-cookbook), next to `recipes/`:

```text
my-cookbook/
  recipes/
  views/
    focus/
      view.toml
      focus.sh
```

Its users show it by its full name:

```toml
default_view = "my-cookbook/focus"
```

Nothing in a cookbook runs until they pick it.
