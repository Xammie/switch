package main

import (
	"fmt"
	"io"
	"strings"
)

// cmdComplete prints tab-completion candidates for the shell scripts from
// "switch init". args are the words after "switch" up to and including the
// word being completed (which may be empty).
//
// Each candidate is one line: "<kind>\t<value>\t<description>", where kind is
// "alias", "command" or "value". Candidates are already filtered, so the shell
// shows them as-is; that lets "switch proj<Tab>" offer "my-project".
//
// Completing the directory for "switch add" is left to the shell itself.
func cmdComplete(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return nil
	}
	current := args[len(args)-1]
	before := args[:len(args)-1]

	emit := func(kind, value, desc string) {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", kind, value, desc)
	}
	emitAliases := func() error {
		aliases, err := loadAliases()
		if err != nil {
			return err
		}
		for _, name := range filterAliases(aliases, current) {
			emit("alias", name, displayPath(aliases[name]))
		}
		return nil
	}

	switch {
	case len(before) == 0:
		for _, c := range commands {
			if strings.HasPrefix(c.name, current) {
				emit("command", c.name, c.help)
			}
		}
		return emitAliases()

	case len(before) == 1:
		switch before[0] {
		case "remove", "rm", "rename", "mv", "list", "ls":
			return emitAliases()
		case "init":
			for _, sh := range []string{"bash", "zsh"} {
				if strings.HasPrefix(sh, current) {
					emit("value", sh, "")
				}
			}
		case "prune":
			if strings.HasPrefix("--dry-run", current) {
				emit("value", "--dry-run", "")
			}
		}
	}
	return nil
}
