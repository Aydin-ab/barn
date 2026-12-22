# pty.zsh WAIT KEYS COMMAND...: runs COMMAND on a terminal of its own and, once the terminal shows WAIT, types KEYS.
# What the terminal showed goes to stdout.
zmodload zsh/zpty || exit 3
wait=$1 keys=$2
shift 2
zpty shell "stty cols 200 rows 30; ${(j: :)${(@q)@}}"

screen=
show() { local text; while zpty -r -t shell text; do screen+=$text; print -rn -- "$text"; done }

for _ in {1..800}; do
  show
  if [[ -n $wait && $screen == *$wait* ]]; then
    zpty -w -n shell "$keys"
    wait=
  fi
  if ! zpty -t shell; then
    show
    exit 0
  fi
  sleep 0.025
done
print -r -- "timed out"
exit 4
