package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// cmdInit prints the shell setup: a function named "switch" that wraps the
// binary, plus tab completion for it.
//
// For "switch <alias>" the function runs the binary to look up the path and
// then cd's in the current shell; every other call is passed straight through.
func cmdInit(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: switch init <bash|zsh>")
	}
	switch args[0] {
	case "bash":
		fmt.Fprint(stdout, shellFunction()+bashCompletion)
	case "zsh":
		fmt.Fprint(stdout, shellFunction()+zshCompletion)
	default:
		return fmt.Errorf("unsupported shell %q (supported: bash, zsh)", args[0])
	}
	return nil
}

func shellFunction() string {
	return fmt.Sprintf(`switch() {
  if [ "$#" -eq 1 ]; then
    case "$1" in
      %s|-*) ;;
      *)
        local dir
        dir="$(SWITCH_SHELL=1 command switch "$1")" && builtin cd -- "$dir"
        return
        ;;
    esac
  fi
  command switch "$@"
}
`, strings.Join(subcommands, "|"))
}

// zshCompletion uses compadd -U because the binary has already filtered the
// candidates, including ones that only contain the typed text.
const zshCompletion = `
_switch() {
  if [[ $words[2] == add && $CURRENT -eq 3 ]]; then
    _files -/
    return
  fi

  local -a aliases alias_disp cmds cmd_disp vals
  local kind name desc ret=1
  while IFS=$'\t' read -r kind name desc; do
    case $kind in
      alias)   aliases+=("$name"); alias_disp+=("$name  -- $desc") ;;
      command) cmds+=("$name");    cmd_disp+=("$name  -- $desc") ;;
      *)       vals+=("$name") ;;
    esac
  done < <(command switch __complete "${(@)words[2,CURRENT]}" 2>/dev/null)

  (( ${#aliases} )) && compadd -U -l -J aliases -X 'aliases' -d alias_disp -a aliases && ret=0
  (( ${#cmds} )) && compadd -U -l -J commands -X 'commands' -d cmd_disp -a cmds && ret=0
  (( ${#vals} )) && compadd -U -a vals && ret=0
  return ret
}
if (( $+functions[compdef] )); then
  compdef _switch switch
fi
`

// bashCompletion sticks to features in bash 3.2, which macOS ships.
const bashCompletion = `
_switch_complete() {
  local cur=${COMP_WORDS[COMP_CWORD]} line
  COMPREPLY=()
  if [[ ${COMP_WORDS[1]} == add && $COMP_CWORD -eq 2 ]]; then
    while IFS= read -r line; do COMPREPLY+=("$line/"); done < <(compgen -d -- "$cur")
    return
  fi
  local kind name desc
  while IFS=$'\t' read -r kind name desc; do
    COMPREPLY+=("$name")
  done < <(command switch __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null)
  # nospace keeps directory completion going; add the space back for a single match.
  if [[ ${#COMPREPLY[@]} -eq 1 ]]; then COMPREPLY[0]+=" "; fi
}
complete -o nospace -F _switch_complete switch
`
