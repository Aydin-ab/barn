# fish completion for barn, printed by `barn completion fish`.
# Barn answers every Tab itself: `barn __complete WORDS...` prints one VALUE<TAB>DESCRIPTION line per candidate,
# then :N, where N is 1 to complete files and 2 to complete folders.

function __barn_complete
    set -l words (commandline -opc)
    set -l word (commandline -ct)
    set -l barn (string replace -r '^~/' "$HOME/" -- $words[1])
    set -e words[1]

    set -l lines ($barn __complete $words "$word" 2>/dev/null)
    set -q lines[1]; or return
    set -l directive $lines[-1]
    set -e lines[-1]
    set -q lines[1]; and printf '%s\n' $lines

    # In --option=PATH, only PATH is completed.
    set -l option (string match -r -- '^-[^=]*=' "$word")
    set -l path (string replace -r -- '^-[^=]*=' '' "$word")
    switch $directive
        case ':1'
            printf '%s\n' "$option"(__fish_complete_path "$path")
        case ':2'
            printf '%s\n' "$option"(__fish_complete_directories "$path")
    end
end

complete -c barn -e
complete -c barn -f -a '(__barn_complete)'
