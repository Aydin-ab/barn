#compdef barn
# zsh completion for barn, printed by `barn completion zsh`.
# Barn answers every Tab itself: `barn __complete WORDS...` prints one VALUE<TAB>DESCRIPTION line per candidate,
# then :N, where N is 1 to complete files and 2 to complete folders.

_barn() {
  local barn=${${(Q)words[1]}/#\~\//$HOME/} out line value about item directive
  local -a lines found joined
  out=$("$barn" __complete "${(@Q)words[2,CURRENT-1]}" "${(Q)PREFIX}" 2>/dev/null) || return 1
  lines=("${(@f)out}")
  directive=$lines[-1]
  lines[-1]=()

  for line in $lines; do
    value=${line%%$'\t'*} about=${line#*$'\t'}
    # _describe splits a value from its description at the first colon that has no backslash.
    item=${${value//\\/\\\\}//:/\\:}${about:+:$about}
    # A value ending in =, such as --var's KEY=, takes more after it, so no space follows it.
    if [[ $value == *= ]]; then joined+=("$item"); else found+=("$item"); fi
  done

  local ret=1
  (( $#found )) && _describe 'barn' found && ret=0
  (( $#joined )) && _describe 'barn' joined -S '' && ret=0
  # In --option=PATH, only PATH is completed.
  [[ $directive == :[12] && $PREFIX == -*=* ]] && compset -P 1 '*='
  case $directive in
    :1) _files && ret=0 ;;
    :2) _files -/ && ret=0 ;;
  esac
  return ret
}

if [[ $funcstack[1] == _barn ]]; then
  _barn "$@"
elif (( $+functions[compdef] )); then
  compdef _barn barn
fi
