package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// cmdInit prints a shell function named "switch" that wraps the binary.
// For "switch <alias>" it runs the binary to look up the path and then cd's
// in the current shell; every other call is passed straight through.
func cmdInit(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: switch init <bash|zsh>")
	}
	switch args[0] {
	case "bash", "zsh":
		fmt.Fprint(stdout, shellFunction())
		return nil
	default:
		return fmt.Errorf("unsupported shell %q (supported: bash, zsh)", args[0])
	}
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
