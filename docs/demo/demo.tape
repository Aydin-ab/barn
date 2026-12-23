# The README's terminal demo: Barn on Claude Code, with a work and a personal account. No agent runs: `claude` is the
# stand-in beside this file, played from recorded output. Render it again with `make demo`, from the repo's root.
Output "docs/pages/assets/demo.gif"

Require bash

Set Shell "bash"
Set Theme "Catppuccin Mocha"
Set FontSize 18
Set Width 1080
Set Height 560
Set Padding 24
Set Framerate 25
Set TypingSpeed 45ms

# A scratch home with its own config, and two accounts that each have their own config folder and usage; nothing real
# is read or written. PATH is cut down to the scratch bin and the system's, so `claude` is the stand-in.
Hide
Type@1ms `repo=$PWD && scratch=$(mktemp -d) && export HOME=$scratch BARN_CONFIG=$scratch/config.toml && cd "$HOME"` Enter
Type@1ms `unset NO_COLOR CLAUDE_CONFIG_DIR XDG_CONFIG_HOME XDG_STATE_HOME XDG_DATA_HOME XDG_CACHE_HOME && export TZ=UTC` Enter
Type@1ms `export PATH="$HOME/bin:/usr/bin:/bin" && mkdir -p accounts/work accounts/personal bin` Enter
Type@1ms `cp "$repo/bin/barn" "$repo/docs/demo/claude" bin/` Enter
Type@1ms `printf '%s\n' "tasks_dir = '$HOME/barn-tasks'" "state_dir = '$HOME/state'" "default_account = 'claude-code:work'" >config.toml` Enter
Type@1ms `printf '%s\n' '[accounts.claude-code]' "work = '$HOME/accounts/work'" "personal = '$HOME/accounts/personal'" >>config.toml` Enter
Type@1ms `printf '%s\n' '[steps]' "open = { shell = 'true' }" >>config.toml` Enter
Type@1ms `echo 0.88 0.41 >accounts/work/usage; echo 0.12 0.09 >accounts/personal/usage; barn accounts --refresh` Enter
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

Type "barn switch fix-login claude-code:personal" Enter
Sleep 2500ms
Type "barn finish fix-login" Enter
Sleep 2s
Type "barn status" Enter
Sleep 4500ms

Hide
Type@1ms `cd / && rm -rf "$scratch"` Enter
Sleep 500ms
