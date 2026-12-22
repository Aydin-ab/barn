# tab.zsh SETUP OUT LINE...: an interactive zsh runs SETUP; then each LINE is typed in it, with a tab. OUT gets a
# line "ready", then the command line that each tab left. What the terminal showed goes to stdout.
zmodload zsh/zpty || exit 3
setup=$1 out=$2
shift 2
: >$out

show() { local text; while zpty -r -t shell text; do print -rn -- "$text"; done }

await() {
  for _ in {1..400}; do
    show
    (( $(wc -l <$out) >= $1 )) && return
    sleep 0.025
  done
  print -r -- "timed out waiting for line $1"
  exit 4
}

zpty shell zsh -f -i
zpty -w shell "stty cols 200; setopt no_beep; dump() { print -r -- \"\$BUFFER\" >>${(q)out}; zle kill-buffer }
zle -N dump; bindkey '^X^D' dump; bindkey '^I' complete-word; $setup; print ready >>${(q)out}"
await 1
n=1
for line in "$@"; do
  zpty -w -n shell "$line"$'\t\C-x\C-d'
  await $((++n))
done
show
zpty -d shell
