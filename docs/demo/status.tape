# The README's dashboard screenshot: `barn` with tasks in every status, on two Claude Code accounts and a Codex one.
# No agent runs: `claude` and `codex` are the stand-ins beside this file. Render it again with `make demo`, from the
# repo's root.
Require bash

Set Shell "bash"
Set Theme "Catppuccin Mocha"
Set FontSize 18
Set Width 1080
Set Height 600
Set Padding 24

# The same scratch home as demo.tape: its own config, accounts with their own config folder and usage, and PATH cut down
# to the scratch bin and the system's, so `claude` and `codex` are the stand-ins. Nothing real is read or written.
Hide
Type@1ms `repo=$PWD && scratch=$(mktemp -d) && export HOME=$scratch BARN_CONFIG=$scratch/config.toml && cd "$HOME"` Enter
Type@1ms `unset NO_COLOR CLAUDE_CONFIG_DIR CODEX_HOME XDG_CONFIG_HOME XDG_STATE_HOME XDG_DATA_HOME XDG_CACHE_HOME && export TZ=UTC` Enter
Type@1ms `export PATH="$HOME/bin:/usr/bin:/bin" && mkdir -p accounts/work accounts/personal accounts/codex bin` Enter
Type@1ms `cp "$repo/bin/barn" "$repo/docs/demo/claude" "$repo/docs/demo/codex" bin/` Enter
Type@1ms `printf '%s\n' "tasks_dir = '$HOME/Tasks'" "state_dir = '$HOME/state'" "default_account = 'claude-code:work'" >config.toml` Enter
Type@1ms `printf '%s\n' '[accounts.claude-code]' "work = '$HOME/accounts/work'" "personal = '$HOME/accounts/personal'" >>config.toml` Enter
Type@1ms `printf '%s\n' '[accounts.codex]' "personal = '$HOME/accounts/codex'" >>config.toml` Enter
Type@1ms `printf '%s\n' '[steps]' "open = { shell = 'true' }" >>config.toml` Enter
Type@1ms `echo 0.88 0.41 >accounts/work/usage; echo 0.12 0.09 >accounts/personal/usage; echo 35 18 >accounts/codex/usage; barn accounts --refresh` Enter

# Two tasks done, three in progress and two to do. publish-api-docs waits on add-rate-limits, through its TASK.md.
# speed-up-search is due in three days. BSD date, then GNU date.
Type@1ms `for t in bump-dependencies fix-flaky-tests; do barn new $t --start && barn finish $t; done` Enter
Type@1ms `barn new fix-login "Fix the login redirect loop" --priority high --start` Enter
Type@1ms `barn new add-dark-mode "Add a dark mode" --start --account claude-code:personal` Enter
Type@1ms `barn new add-rate-limits "Rate-limit the public API" --start --account codex:personal` Enter
Type@1ms `due=$(date -v+3d +%F 2>/dev/null || date -d '+3 days' +%F)` Enter
Type@1ms `barn new speed-up-search "Make search faster" --priority high --due $due; barn new publish-api-docs "Publish the API docs"` Enter
Type@1ms `sed 's/^source:.*/depends_on: [add-rate-limits]/' Tasks/todo/publish-api-docs/TASK.md >t && cp t Tasks/todo/publish-api-docs/TASK.md` Enter

# Tasks started and finished some minutes ago: Barn reads both times from a task's .barn.json. BSD date, then GNU date.
Type@1ms `ago() { date -u -v-"$1"M +%FT%T+00:00 2>/dev/null || date -u -d "$1 minutes ago" +%FT%T+00:00; }` Enter
Type@1ms `set_time() { f=Tasks/$1/.barn.json; sed "s/^  \"$2\": .*/  \"$2\": \"$(ago $3)\",/" $f >t && cp t $f; }` Enter
Type@1ms `for t in "fix-login 72" "add-dark-mode 26" "add-rate-limits 4"; do set_time in-progress/${t% *} started_at ${t#* }; done` Enter
Type@1ms `for t in "bump-dependencies 205" "fix-flaky-tests 94"; do set_time done/${t% *} finished_at ${t#* }; done` Enter
Sleep 4s

# One prompt, then none after the output, and no cursor.
Type@1ms `PS1='$ ' PROMPT_COMMAND='PROMPT_COMMAND="PS1="'; printf '\033[?25l'; clear` Enter
Sleep 1s
Show

Type "barn" Enter
Sleep 2s
Screenshot "docs/pages/assets/status.png"
Sleep 500ms

Hide
Type@1ms `cd / && rm -rf "$scratch"` Enter
Sleep 500ms
