#!/bin/sh
# Try Barn in a scratch folder, on the fake harness.
#
#   scripts/try.sh [--check] [FOLDER]
#
# Builds barn from this repo into FOLDER/bin, then a scratch Barn in FOLDER (default ${TMPDIR:-/tmp}/barn-try): a config, a tasks folder, two fake
# accounts and three sample tasks. Then prints the commands to try. With --check it also runs them itself
# and fails loudly on the first one that doesn't do what it should.
#
# It never touches ~/Tasks, ~/.config/barn, ~/.local/state/barn, ~/.cache/barn or any harness config:
# BARN_CONFIG points into FOLDER, and the config's tasks_dir, state_dir and cache_dir do too.

set -eu

check=0
dir=""
for arg in "$@"; do
	case "$arg" in
	--check) check=1 ;;
	-h | --help)
		sed -n '2,11p' "$0" | sed 's/^# \{0,1\}//'
		exit 0
		;;
	-*)
		echo "try.sh: unknown option $arg" >&2
		exit 2
		;;
	*) dir="$arg" ;;
	esac
done

repo=$(cd "$(dirname "$0")/.." && pwd)
dir=${dir:-${TMPDIR:-/tmp}/barn-try}
dir=${dir%/}
marker="$dir/.barn-try"

if [ -e "$dir" ] && [ -n "$(ls -A "$dir" 2>/dev/null)" ]; then
	if [ ! -e "$marker" ]; then
		echo "try.sh: $dir exists and isn't a Barn try folder; pick another folder" >&2
		exit 1
	fi
	rm -rf "$dir"
fi
mkdir -p "$dir"
dir=$(cd "$dir" && pwd)
marker="$dir/.barn-try"
: >"$marker"

if ! command -v go >/dev/null 2>&1; then
	echo "try.sh: go isn't installed; see README.md" >&2
	exit 1
fi
barn_cmd="$dir/bin/barn"
(cd "$repo" && go build -o "$barn_cmd" ./cmd/barn)

BARN_CONFIG="$dir/config.toml"
export BARN_CONFIG
unset BARN_FAKE_DIR 2>/dev/null || true

run_barn() {
	"$barn_cmd" "$@"
}

mkdir -p "$dir/accounts/demo" "$dir/accounts/second" "$dir/fake"

cat >"$BARN_CONFIG" <<EOF
# A scratch Barn, made by scripts/try.sh. Everything it writes stays in $dir.
tasks_dir = "$dir/Tasks"
state_dir = "$dir/state"
cache_dir = "$dir/cache"
default_account = "fake:demo"

[accounts.fake]
demo = "$dir/accounts/demo"
second = "$dir/accounts/second"

# A real account. Starting a task on it launches a real Claude Code session, which spends that
# account's tokens.
# [accounts.claude-code]
# work = "~/.claude"

[harness.fake]
dir = "$dir/fake"
usage_every = "1m"

# On a usage limit, switch every in-progress task on the limited account to fake:second.
# [steps]
# on_limit = { switch_to = "fake:second" }
EOF

cat >"$dir/simulate-limit.sh" <<'EOF'
#!/bin/sh
# simulate-limit.sh ACCOUNT: puts a fake account at 100% of its 5-hour window, in usage-ACCOUNT.json.
# `barn accounts` shows it at limit, and `barn watch` raises harness.limit from it.
set -eu
account=${1:?usage: simulate-limit.sh ACCOUNT}
folder=$(dirname "$0")/fake
now=$(date -u +%Y-%m-%dT%H:%M:%S+00:00)
resets=$(( $(date -u +%s) + 7200 ))
resets=$(date -u -r "$resets" +%Y-%m-%dT%H:%M:%S+00:00 2>/dev/null || date -u -d "@$resets" +%Y-%m-%dT%H:%M:%S+00:00)
printf '{"windows": [{"name": "5-hour", "used_pct": 100.0, "resets_at": "%s", "status": "rejected"}], "read_at": "%s"}\n' \
	"$resets" "$now" >"$folder/usage-$account.json"
echo "fake:$account is at its limit until $resets."
EOF
chmod +x "$dir/simulate-limit.sh"

due=$(date -v+2d +%Y-%m-%d 2>/dev/null || date -d '+2 days' +%Y-%m-%d)
run_barn new fix-login "Fix the login redirect loop on the settings page." --priority high --due "$due" >/dev/null
run_barn new write-notes "Write the release notes for 0.3." --type writing >/dev/null
run_barn new ship-release "Tag and ship 0.3 once the login fix is in." --type coding >/dev/null
task_md="$dir/Tasks/todo/ship-release/TASK.md"
awk 'NR > 1 && !done && $0 == "---" { print "depends_on:"; print "- fix-login"; done = 1 } { print }' \
	"$task_md" >"$task_md.tmp"
mv "$task_md.tmp" "$task_md"

t=fix-login
t2=write-notes
cat <<EOF
A scratch Barn is ready in $dir, with three tasks on the fake harness.

In your shell (this points barn at the scratch config, for this shell only):

  export BARN_CONFIG="$BARN_CONFIG"
EOF
cat <<EOF
  barn() { "$barn_cmd" "\$@"; }      # the barn just built from this repo
EOF
echo
echo "Then try:"
echo
show() { printf '  %3s. %s\n       %s\n' "$1" "$2" "$3"; }
show 1 "barn" "the dashboard: three tasks to do, two accounts"
show 2 "barn start $t --no-open" "launches it on fake:demo, the default"
show 3 "barn attach $t" "opens its session; the fake one prints \"attached <id>\""
show 4 "barn" "$t is in progress; ship-release waits on it"
show 5 "barn switch $t fake:second --no-open" "moves its session to the other account, by hand"
show 6 "barn start $t2 --no-open" "a second task, on fake:demo"
show 7 "sh \"$dir/simulate-limit.sh\" demo && barn accounts --refresh" \
	"first uncomment [steps] on_limit in \$BARN_CONFIG; then fake:demo hits its limit: usage-demo.json at 100%"
show 8 "barn watch --once" "raises harness.limit for fake:demo; on_limit moves $t2 to fake:second"
show 9 "barn" "$t2 is on fake:second now; fake:demo is at limit"
show 10 "barn finish $t" "stops its session and moves it to done; ship-release stops waiting"
show 11 "barn events" "what happened, newest last: harness.limit, then task.switched for $t2"
show 12 "barn validate" "each TASK.md in to do and in progress checks out"
echo
echo "Start over any time with: $0 \"$dir\""

[ "$check" = 1 ] || exit 0

echo
echo "Checking each step:"
out="$dir/.out"

fail() {
	echo "FAIL  $1" >&2
	sed 's/^/      /' "$out" >&2
	exit 1
}

# step N LABEL EXPECTED CMD...: runs CMD, which must exit 0 and print EXPECTED (an extended regex).
step() {
	n=$1 label=$2 expected=$3
	shift 3
	"$@" >"$out" 2>&1 && rc=0 || rc=$?
	if [ "$rc" = 0 ]; then
		grep -Eq -- "$expected" "$out" || fail "$n. $label: expected /$expected/ in its output"
		echo "ok    $n. $label"
	else
		fail "$n. $label (exit $rc)"
	fi
}

uncomment_on_limit() {
	sed -e 's/^# \[steps\]$/[steps]/' -e 's/^# on_limit = /on_limit = /' "$BARN_CONFIG" >"$BARN_CONFIG.tmp"
	mv "$BARN_CONFIG.tmp" "$BARN_CONFIG"
	echo "uncommented on_limit"
}

step 1 "barn" "fix-login +high +$due" run_barn
step 2 "barn start $t --no-open" "Started $t on fake:demo" run_barn start "$t" --no-open
step 3 "barn attach $t" "attached f0001" run_barn attach "$t"
step 4 "barn" "ship-release +medium +$t" run_barn
step 5 "barn switch $t fake:second --no-open" "$t" run_barn switch "$t" fake:second --no-open
step 6 "barn start $t2 --no-open" "Started $t2 on fake:demo" run_barn start "$t2" --no-open
step 7 "uncomment on_limit" "uncommented" uncomment_on_limit
step 7 "a limit on fake:demo" "fake:demo +fake +yes +100%.*at limit" sh -c "sh '$dir/simulate-limit.sh' demo && '$barn_cmd' accounts --refresh"
step 8 "barn watch --once" "harness\.limit fake:demo 5-hour 100%" run_barn watch --once
step 9 "barn" "$t2 +fake:second" run_barn
step 10 "barn finish $t" "Finished $t; session f0002 stopped" run_barn finish "$t"
step 11 "barn events: harness.limit" "harness\.limit +fake:demo" run_barn events
step 11 "barn events: task.switched" "task\.switched +$t2" run_barn events
step 11 "barn events: task.finished" "task\.finished +$t" run_barn events
step 12 "barn validate" "All tasks in to do and in progress are valid" run_barn validate
step 12 "barn status --json" '"api_version": 1' run_barn status --json

echo "All steps passed."
