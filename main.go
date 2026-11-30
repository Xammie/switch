package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
)

const version = "0.2.0"

const usage = `switch - jump to directories by alias

Usage:
  switch <alias>              Go to the directory registered as <alias>
  switch add <dir> <alias>    Register <dir> under <alias>
  switch remove <alias>       Remove an alias (also: rm)
  switch list                 List all aliases (also: ls)
  switch init <bash|zsh>      Print the shell function that makes "switch <alias>" cd
  switch --version            Print the version

A program can't change your shell's directory by itself, so "switch <alias>"
needs a small shell function. Add this line to your ~/.zshrc (or ~/.bashrc):

  eval "$(switch init zsh)"
`

// subcommands are the words that can't be used as aliases.
// The shell function from "switch init" uses this list too.
var subcommands = []string{"add", "remove", "rm", "list", "ls", "init", "help"}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}

	var err error
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	case "-v", "--version":
		fmt.Fprintln(stdout, "switch", version)
		return 0
	case "add":
		err = cmdAdd(args[1:], stdout)
	case "remove", "rm":
		err = cmdRemove(args[1:], stdout)
	case "list", "ls":
		err = cmdList(args[1:], stdout)
	case "init":
		err = cmdInit(args[1:], stdout)
	default:
		err = cmdResolve(args, stdout, stderr)
	}

	if err != nil {
		fmt.Fprintln(stderr, "switch:", err)
		return 1
	}
	return 0
}

func cmdAdd(args []string, stdout io.Writer) error {
	if len(args) != 2 {
		return errors.New("usage: switch add <dir> <alias>")
	}
	dir, alias := args[0], args[1]

	if err := validateAlias(alias); err != nil {
		return err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("%s: no such directory", abs)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", abs)
	}

	aliases, err := loadAliases()
	if err != nil {
		return err
	}
	old, existed := aliases[alias]
	aliases[alias] = abs
	if err := saveAliases(aliases); err != nil {
		return err
	}

	if existed && old != abs {
		fmt.Fprintf(stdout, "Updated %s -> %s (was %s)\n", alias, abs, old)
	} else {
		fmt.Fprintf(stdout, "Added %s -> %s\n", alias, abs)
	}
	return nil
}

func cmdRemove(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: switch remove <alias>")
	}
	alias := args[0]

	aliases, err := loadAliases()
	if err != nil {
		return err
	}
	if _, ok := aliases[alias]; !ok {
		return fmt.Errorf("unknown alias %q", alias)
	}
	delete(aliases, alias)
	if err := saveAliases(aliases); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Removed %s\n", alias)
	return nil
}

func cmdList(args []string, stdout io.Writer) error {
	if len(args) != 0 {
		return errors.New("usage: switch list")
	}
	aliases, err := loadAliases()
	if err != nil {
		return err
	}
	if len(aliases) == 0 {
		fmt.Fprintln(stdout, "No aliases yet. Add one with: switch add <dir> <alias>")
		return nil
	}

	names := make([]string, 0, len(aliases))
	for name := range aliases {
		names = append(names, name)
	}
	slices.Sort(names)

	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	for _, name := range names {
		fmt.Fprintf(tw, "%s\t%s\n", name, aliases[name])
	}
	return tw.Flush()
}

// cmdResolve prints the directory for an alias. The shell function from
// "switch init" captures that output and cd's into it.
func cmdResolve(args []string, stdout, stderr io.Writer) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("unknown command %q (see: switch --help)", strings.Join(args, " "))
	}
	alias := args[0]

	aliases, err := loadAliases()
	if err != nil {
		return err
	}
	dir, ok := aliases[alias]
	if !ok {
		return fmt.Errorf("unknown alias %q (see: switch list)", alias)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("alias %q points to %s, which no longer exists", alias, dir)
	}

	fmt.Fprintln(stdout, dir)
	if os.Getenv("SWITCH_SHELL") == "" && isTerminal(stdout) {
		fmt.Fprintln(stderr, `switch: only printed the path. To make "switch <alias>" change directory, add this to your shell config:`)
		fmt.Fprintln(stderr, `  eval "$(switch init zsh)"`)
	}
	return nil
}

func validateAlias(alias string) error {
	switch {
	case alias == "":
		return errors.New("alias can't be empty")
	case strings.HasPrefix(alias, "-"):
		return fmt.Errorf("alias %q can't start with '-'", alias)
	case strings.ContainsAny(alias, " \t\n/"):
		return fmt.Errorf("alias %q can't contain spaces or '/'", alias)
	case slices.Contains(subcommands, alias):
		return fmt.Errorf("alias %q is reserved for a switch command", alias)
	}
	return nil
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
