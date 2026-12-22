# The README's terminal demo, on the fake harness. Render it again with `make demo`, from the repo's root.
Output "docs/pages/assets/demo.gif"

Require bash

Set Shell "bash"
Set Theme "Catppuccin Mocha"
Set FontSize 18
Set Width 1000
Set Height 560
Set Padding 24
Set Framerate 25
Set TypingSpeed 45ms

# A scratch home with its own config, two fake accounts and their usage; nothing real is read or written.
Hide
Type@1ms `repo=$PWD && scratch=$(mktemp -d) && export HOME=$scratch BARN_CONFIG=$scratch/config.toml && cd "$HOME"` Enter
Type@1ms `unset BARN_FAKE_DIR XDG_CONFIG_HOME XDG_STATE_HOME XDG_DATA_HOME XDG_CACHE_HOME && export TZ=UTC` Enter
Type@1ms `mkdir -p accounts/demo accounts/second fake bin && cp "$repo/bin/barn" bin/ && export PATH="$HOME/bin:$PATH"` Enter
Type@1ms `printf '%s\n' "tasks_dir = '$HOME/Tasks'" "state_dir = '$HOME/state'" "default_account = 'fake:demo'" >config.toml` Enter
Type@1ms `printf '%s\n' '[accounts.fake]' "demo = '$HOME/accounts/demo'" "second = '$HOME/accounts/second'" >>config.toml` Enter
Type@1ms `printf '%s\n' '[harness.fake]' "dir = '$HOME/fake'" '[steps]' "open = { shell = 'true' }" >>config.toml` Enter
Type@1ms `at() { t=$(($(date +%s) + $1)); date -r $t +%Y-%m-%dT%H:%M:%S+00:00 2>/dev/null || date -d @$t +%Y-%m-%dT%H:%M:%S+00:00; }` Enter
Type@1ms `window() { printf '{"name": "%s", "used_pct": %s, "resets_at": "%s", "status": "allowed"}' "$1" "$2" "$(at $3)"; }` Enter
Type@1ms `usage() { echo "{\"windows\": [$(window 5-hour $2 7200), $(window weekly $3 259200)], \"read_at\": \"$(at 0)\"}" >"fake/usage-$1.json"; }` Enter
Type@1ms `usage demo 88.0 41.0; usage second 12.0 9.0; barn accounts --refresh` Enter
Sleep 2s
Type@1ms `PS1='$ '; clear` Enter
Sleep 1s
Show

Sleep 500ms
Type `barn new fix-login "Fix the login redirect"` Enter
Sleep 1500ms
Type "barn start fix-login" Enter
Sleep 2s
Type "barn status" Enter
Sleep 4500ms

Hide
Ctrl+L
Sleep 300ms
Show

Type "barn switch fix-login fake:second" Enter
Sleep 2500ms
Type "barn finish fix-login" Enter
Sleep 2s
Type "barn status" Enter
Sleep 4500ms

Hide
Type@1ms `cd / && rm -rf "$scratch"` Enter
Sleep 500ms
