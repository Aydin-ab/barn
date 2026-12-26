# Make your own dashboard

Barn comes with a default [dashboard](tasks.md#view-the-dashboard) that you can customize with views. A view is a script that reads your tasks and accounts as JSON and prints what you want to see.

## Make a view

1. Write the view's `view.toml` in a new folder of your [views folder](reference/files.md#your-views-folder), such as `~/.config/barn/views/focus/`:

    ```toml
    description = "What's running, and what's next by priority"
    shell = "./focus.sh"
    ```

    `shell` runs in the view's folder.

2. Write the script, which reads [the JSON](reference/config/views.md#what-a-view-reads) on stdin and prints your dashboard. This example lists the tasks in progress with their account, then the tasks to do sorted by their `priority` key from high to low:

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

    !!! warning

        Don't forget to make the script executable:

        ```sh
        chmod +x ~/.config/barn/views/focus/focus.sh
        ```

3. Print the view:

    ```sh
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

## Make it the default

You can set the default view in your config:

```toml
default_view = "focus"
```

You can still print another view with `barn status --view`.

## Keep it on screen

Add `--live` to keep the dashboard up:

```sh
barn status --live
```

By default, Barn checks every 30 seconds. You can change the interval in the view's `view.toml`:

```toml
description = "What's running, and what's next by priority"
shell = "./focus.sh"
interval = "10s"
```

Or with the `--interval` flag:

```sh
barn status --interval 10s
```

Watching costs no more usage than running `barn` because every check reuses the accounts' latest [usage reads](explanation/usage-and-limits.md#how-usage-is-read).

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

## Share it in a cookbook

Put the view in a `views/` folder next to `recipes/` in [your cookbook](cookbooks.md#write-a-cookbook):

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
