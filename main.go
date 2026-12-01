package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
)

const version = "1.0.0"

const usage = `switch - jump to directories by alias

Usage:
  switch <alias>              Go to the directory registered as <alias>
                              (a unique part of an alias works too, e.g. "sw" for "switch-cli")
  switch add <dir> <alias>    Register <dir> under <alias>
  switch remove <alias>       Remove an alias (also: rm)
  switch rename <old> <new>   Rename an alias (also: mv)
  switch list [filter]        List aliases, or only those containing filter (also: ls)
  switch prune [--dry-run]    Remove aliases whose directory no longer exists
  switch init <bash|zsh>      Print the shell setup: the function that makes
                              "switch <alias>" cd, plus tab completion
  switch --version            Print the version

A program can't change your shell's directory by itself, so "switch <alias>"
needs a small shell function. Add this line to your ~/.zshrc (or ~/.bashrc),
after oh-my-zsh or compinit is loaded so tab completion works:

  eval "$(switch init zsh)"
`

// commands are the subcommands offered by tab completion.
var commands = []struct{ name, help string }{
	{"add", "register a directory under an alias"},
	{"list", "list aliases, optionally filtered"},
	{"remove", "remove an alias"},
	{"rename", "rename an alias"},
	{"prune", "remove aliases whose directory is gone"},
	{"init", "print the shell setup"},
}

// subcommands are the words that can't be used as aliases: the commands
// above plus their short forms. The shell function from "switch init"
// passes these straight to the binary instead of treating them as aliases.
var subcommands = []string{"add", "remove", "rm", "rename", "mv", "list", "ls", "prune", "init", "help", "__complete"}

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
	case "rename", "mv":
		err = cmdRename(args[1:], stdout)
	case "list", "ls":
		err = cmdList(args[1:], stdout)
	case "prune":
		err = cmdPrune(args[1:], stdout)
	case "init":
		err = cmdInit(args[1:], stdout)
	case "__complete":
		err = cmdComplete(args[1:], stdout)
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
		fmt.Fprintf(stdout, "Updated %s -> %s (was %s)\n", alias, displayPath(abs), displayPath(old))
	} else {
		fmt.Fprintf(stdout, "Added %s -> %s\n", alias, displayPath(abs))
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

// cmdRename gives an alias a new name. Like remove, it needs the exact old
// name, and it won't overwrite an alias that already has the new name.
func cmdRename(args []string, stdout io.Writer) error {
	if len(args) != 2 {
		return errors.New("usage: switch rename <old> <new>")
	}
	oldName, newName := args[0], args[1]

	if err := validateAlias(newName); err != nil {
		return err
	}
	aliases, err := loadAliases()
	if err != nil {
		return err
	}
	dir, ok := aliases[oldName]
	if !ok {
		return fmt.Errorf("unknown alias %q", oldName)
	}
	if oldName == newName {
		return fmt.Errorf("alias is already called %q", newName)
	}
	if existing, taken := aliases[newName]; taken {
		return fmt.Errorf("alias %q already exists (-> %s); remove it first", newName, displayPath(existing))
	}

	delete(aliases, oldName)
	aliases[newName] = dir
	if err := saveAliases(aliases); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Renamed %s to %s (-> %s)\n", oldName, newName, displayPath(dir))
	return nil
}

// cmdList prints aliases and their directories. With a filter it shows only
// the aliases whose name contains it, ignoring case.
func cmdList(args []string, stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("usage: switch list [filter]")
	}
	aliases, err := loadAliases()
	if err != nil {
		return err
	}
	if len(aliases) == 0 {
		fmt.Fprintln(stdout, "No aliases yet. Add one with: switch add <dir> <alias>")
		return nil
	}

	filter := ""
	if len(args) == 1 {
		filter = strings.ToLower(args[0])
	}
	var names []string
	for name := range aliases {
		if strings.Contains(strings.ToLower(name), filter) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return fmt.Errorf("no aliases match %q", args[0])
	}
	slices.Sort(names)
	return writeAliasTable(stdout, aliases, names, "")
}

// cmdPrune removes aliases whose directory no longer exists.
// With --dry-run it only shows what would be removed.
func cmdPrune(args []string, stdout io.Writer) error {
	dryRun := false
	switch {
	case len(args) == 0:
	case len(args) == 1 && (args[0] == "--dry-run" || args[0] == "-n"):
		dryRun = true
	default:
		return errors.New("usage: switch prune [--dry-run]")
	}

	aliases, err := loadAliases()
	if err != nil {
		return err
	}
	var gone []string
	for name, dir := range aliases {
		if isMissingDir(dir) {
			gone = append(gone, name)
		}
	}
	if len(gone) == 0 {
		fmt.Fprintln(stdout, "Nothing to prune: every alias points to an existing directory.")
		return nil
	}
	slices.Sort(gone)

	if dryRun {
		fmt.Fprintln(stdout, "Would remove:")
		return writeAliasTable(stdout, aliases, gone, "  ")
	}

	removed := map[string]string{}
	for _, name := range gone {
		removed[name] = aliases[name]
		delete(aliases, name)
	}
	if err := saveAliases(aliases); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Removed:")
	return writeAliasTable(stdout, removed, gone, "  ")
}

// isMissingDir reports whether dir is definitely gone: it doesn't exist or
// is no longer a directory. Other errors, such as no permission to look,
// don't count, so prune never removes an alias it isn't sure about.
func isMissingDir(dir string) bool {
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	return err == nil && !info.IsDir()
}

// cmdResolve prints the directory for an alias. The shell function from
// "switch init" captures that output and cd's into it.
func cmdResolve(args []string, stdout, stderr io.Writer) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("unknown command %q (see: switch --help)", strings.Join(args, " "))
	}
	query := args[0]

	aliases, err := loadAliases()
	if err != nil {
		return err
	}
	matches := matchAliases(aliases, query)
	switch len(matches) {
	case 0:
		return fmt.Errorf("unknown alias %q (see: switch list)", query)
	case 1:
	default:
		var options strings.Builder
		writeAliasTable(&options, aliases, matches, "  ")
		return fmt.Errorf("%q matches more than one alias:\n%s", query, strings.TrimRight(options.String(), "\n"))
	}
	alias := matches[0]
	dir := aliases[alias]
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("alias %q points to %s, which no longer exists", alias, displayPath(dir))
	}

	fmt.Fprintln(stdout, dir)
	if os.Getenv("SWITCH_SHELL") == "" && isTerminal(stdout) {
		fmt.Fprintln(stderr, `switch: only printed the path. To make "switch <alias>" change directory, add this to your shell config:`)
		fmt.Fprintln(stderr, `  eval "$(switch init zsh)"`)
	}
	return nil
}

// matchAliases finds the aliases that query refers to, trying in order:
//  1. an exact match
//  2. aliases that start with query (ignoring case)
//  3. aliases that contain query (ignoring case)
//
// It returns the matches from the first step that finds any, sorted by name.
// One result means a unique match; more than one means query is ambiguous.
func matchAliases(aliases map[string]string, query string) []string {
	if _, ok := aliases[query]; ok {
		return []string{query}
	}
	return filterAliases(aliases, query)
}

// filterAliases returns the aliases that start with query, or if none do,
// those that contain it (both ignoring case), sorted by name.
// An empty query returns every alias.
func filterAliases(aliases map[string]string, query string) []string {
	q := strings.ToLower(query)
	var prefix, contains []string
	for name := range aliases {
		lower := strings.ToLower(name)
		switch {
		case strings.HasPrefix(lower, q):
			prefix = append(prefix, name)
		case strings.Contains(lower, q):
			contains = append(contains, name)
		}
	}

	matches := prefix
	if len(matches) == 0 {
		matches = contains
	}
	slices.Sort(matches)
	return matches
}

// writeAliasTable writes the given aliases and their directories as aligned columns.
func writeAliasTable(w io.Writer, aliases map[string]string, names []string, indent string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, name := range names {
		fmt.Fprintf(tw, "%s%s\t%s\n", indent, name, displayPath(aliases[name]))
	}
	return tw.Flush()
}

// displayPath shortens a path inside the home directory to start with "~",
// e.g. /Users/max/project-a becomes ~/project-a. It's for showing paths to
// people only; aliases are stored and resolved as full paths.
func displayPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	home = filepath.Clean(home)
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return path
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
