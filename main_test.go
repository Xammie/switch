package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// switchCmd runs the CLI with an isolated config dir and returns exit code and output.
func switchCmd(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func setup(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	return t.TempDir()
}

func TestAddResolveRemove(t *testing.T) {
	dir := setup(t)

	if code, _, errOut := switchCmd(t, "add", dir, "proj"); code != 0 {
		t.Fatalf("add failed: %s", errOut)
	}

	code, out, _ := switchCmd(t, "proj")
	if code != 0 || strings.TrimSpace(out) != dir {
		t.Fatalf("resolve: got code %d, output %q, want %q", code, out, dir)
	}

	_, out, _ = switchCmd(t, "list")
	if !strings.Contains(out, "proj") || !strings.Contains(out, dir) {
		t.Fatalf("list output missing alias: %q", out)
	}

	if code, _, errOut := switchCmd(t, "remove", "proj"); code != 0 {
		t.Fatalf("remove failed: %s", errOut)
	}
	if code, _, _ := switchCmd(t, "proj"); code == 0 {
		t.Fatal("resolve succeeded after remove")
	}
}

func TestAddStoresAbsolutePath(t *testing.T) {
	dir := setup(t)
	t.Chdir(filepath.Dir(dir))

	switchCmd(t, "add", filepath.Base(dir), "rel")
	_, out, _ := switchCmd(t, "rel")
	if strings.TrimSpace(out) != dir {
		t.Fatalf("got %q, want %q", strings.TrimSpace(out), dir)
	}
}

func TestAddOverwrites(t *testing.T) {
	dir1 := setup(t)
	dir2 := t.TempDir()

	switchCmd(t, "add", dir1, "x")
	_, out, _ := switchCmd(t, "add", dir2, "x")
	if !strings.HasPrefix(out, "Updated") {
		t.Fatalf("expected update message, got %q", out)
	}
	_, out, _ = switchCmd(t, "x")
	if strings.TrimSpace(out) != dir2 {
		t.Fatalf("got %q, want %q", out, dir2)
	}
}

func TestAddRejects(t *testing.T) {
	dir := setup(t)
	file := filepath.Join(dir, "file.txt")
	os.WriteFile(file, nil, 0o644)

	cases := map[string][]string{
		"missing dir":     {"add", filepath.Join(dir, "nope"), "a"},
		"file, not dir":   {"add", file, "a"},
		"reserved alias":  {"add", dir, "list"},
		"dash alias":      {"add", dir, "-x"},
		"slash alias":     {"add", dir, "a/b"},
		"wrong arg count": {"add", dir},
	}
	for name, args := range cases {
		if code, _, _ := switchCmd(t, args...); code == 0 {
			t.Errorf("%s: expected failure", name)
		}
	}
}

func TestResolveUnknownAndDeletedDir(t *testing.T) {
	dir := setup(t)

	if code, _, errOut := switchCmd(t, "nope"); code == 0 || !strings.Contains(errOut, "unknown alias") {
		t.Fatalf("unknown alias: code %d, stderr %q", code, errOut)
	}

	gone := filepath.Join(dir, "gone")
	os.Mkdir(gone, 0o755)
	switchCmd(t, "add", gone, "gone")
	os.Remove(gone)
	if code, _, errOut := switchCmd(t, "gone"); code == 0 || !strings.Contains(errOut, "no longer exists") {
		t.Fatalf("deleted dir: code %d, stderr %q", code, errOut)
	}
}

func TestInit(t *testing.T) {
	code, out, _ := switchCmd(t, "init", "zsh")
	if code != 0 || !strings.Contains(out, "builtin cd") {
		t.Fatalf("init zsh: code %d, output %q", code, out)
	}
	for _, sub := range subcommands {
		if !strings.Contains(out, sub) {
			t.Errorf("shell function doesn't pass through %q", sub)
		}
	}
	if code, _, _ := switchCmd(t, "init", "fish"); code == 0 {
		t.Fatal("expected unsupported shell to fail")
	}
}

func TestMatchAliases(t *testing.T) {
	aliases := map[string]string{
		"api":       "/a",
		"api-gw":    "/b",
		"web":       "/c",
		"website":   "/d",
		"MyProject": "/e",
		"old-proj":  "/f",
		"blog":      "/g",
	}
	cases := []struct {
		query string
		want  []string
	}{
		{"api", []string{"api"}},                    // exact match wins over prefix "api-gw"
		{"api-", []string{"api-gw"}},                // unique prefix
		{"webs", []string{"website"}},               // unique prefix
		{"we", []string{"web", "website"}},          // ambiguous prefix
		{"myp", []string{"MyProject"}},              // case-insensitive
		{"proj", []string{"MyProject", "old-proj"}}, // ambiguous substring
		{"log", []string{"blog"}},                   // unique substring
		{"b", []string{"blog"}},                     // prefix beats substring ("api-gw", "web", "website")
		{"zzz", nil},                                // no match
	}
	for _, c := range cases {
		got := matchAliases(aliases, c.query)
		if !slices.Equal(got, c.want) {
			t.Errorf("matchAliases(%q) = %v, want %v", c.query, got, c.want)
		}
	}
}

func TestResolvePartial(t *testing.T) {
	dir := setup(t)
	other := t.TempDir()
	switchCmd(t, "add", dir, "project-one")
	switchCmd(t, "add", other, "project-two")

	code, out, _ := switchCmd(t, "one")
	if code != 0 || strings.TrimSpace(out) != dir {
		t.Fatalf("unique partial: code %d, output %q, want %q", code, out, dir)
	}

	code, out, errOut := switchCmd(t, "proj")
	if code == 0 || out != "" {
		t.Fatalf("ambiguous: expected failure with no stdout, got code %d, stdout %q", code, out)
	}
	for _, want := range []string{"more than one alias", "project-one", "project-two", dir, other} {
		if !strings.Contains(errOut, want) {
			t.Errorf("ambiguous stderr missing %q:\n%s", want, errOut)
		}
	}
}

func TestDisplayPath(t *testing.T) {
	t.Setenv("HOME", "/Users/max")
	cases := map[string]string{
		"/Users/max":             "~",
		"/Users/max/project-a":   "~/project-a",
		"/Users/max/a/b":         "~/a/b",
		"/Users/maxwell/project": "/Users/maxwell/project", // only whole path segments match
		"/opt/project":           "/opt/project",
	}
	for in, want := range cases {
		if got := displayPath(in); got != want {
			t.Errorf("displayPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOutputUsesTilde(t *testing.T) {
	setup(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	proj := filepath.Join(home, "project-a")
	os.Mkdir(proj, 0o755)

	_, out, _ := switchCmd(t, "add", proj, "a")
	if !strings.Contains(out, "~/project-a") {
		t.Errorf("add output not shortened: %q", out)
	}
	_, out, _ = switchCmd(t, "list")
	if !strings.Contains(out, "~/project-a") || strings.Contains(out, home) {
		t.Errorf("list output not shortened: %q", out)
	}
	// The resolved path must stay absolute so the shell can cd into it.
	_, out, _ = switchCmd(t, "a")
	if strings.TrimSpace(out) != proj {
		t.Errorf("resolve output = %q, want %q", out, proj)
	}
}

func TestPrune(t *testing.T) {
	dir := setup(t)
	keep := filepath.Join(dir, "keep")
	gone := filepath.Join(dir, "gone")
	alsoGone := filepath.Join(dir, "also-gone")
	for _, d := range []string{keep, gone, alsoGone} {
		os.Mkdir(d, 0o755)
	}
	switchCmd(t, "add", keep, "keep")
	switchCmd(t, "add", gone, "gone")
	switchCmd(t, "add", alsoGone, "also-gone")
	os.Remove(gone)
	os.Remove(alsoGone)
	os.WriteFile(alsoGone, nil, 0o644) // replaced by a file: no longer a directory

	// A dry run reports but keeps everything.
	code, out, _ := switchCmd(t, "prune", "--dry-run")
	if code != 0 || !strings.Contains(out, "Would remove") || !strings.Contains(out, "gone") {
		t.Fatalf("dry run: code %d, output %q", code, out)
	}
	if aliases, _ := loadAliases(); len(aliases) != 3 {
		t.Fatalf("dry run changed aliases: %v", aliases)
	}

	code, out, _ = switchCmd(t, "prune")
	if code != 0 || !strings.Contains(out, "also-gone") || !strings.Contains(out, gone) || strings.Contains(out, "keep") {
		t.Fatalf("prune: code %d, output %q", code, out)
	}
	aliases, _ := loadAliases()
	if len(aliases) != 1 || aliases["keep"] != keep {
		t.Fatalf("after prune: %v", aliases)
	}

	_, out, _ = switchCmd(t, "prune")
	if !strings.Contains(out, "Nothing to prune") {
		t.Fatalf("second prune: %q", out)
	}
	if code, _, _ := switchCmd(t, "prune", "extra"); code == 0 {
		t.Fatal("prune with unknown argument should fail")
	}
}

func TestRename(t *testing.T) {
	dir := setup(t)
	other := t.TempDir()
	switchCmd(t, "add", dir, "old")
	switchCmd(t, "add", other, "taken")

	code, out, errOut := switchCmd(t, "rename", "old", "new")
	if code != 0 || !strings.Contains(out, "Renamed old to new") {
		t.Fatalf("rename: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	aliases, _ := loadAliases()
	if _, ok := aliases["old"]; ok || aliases["new"] != dir {
		t.Fatalf("after rename: %v", aliases)
	}

	// The short form works too.
	if code, _, errOut := switchCmd(t, "mv", "new", "newer"); code != 0 {
		t.Fatalf("mv: %s", errOut)
	}

	cases := map[string][]string{
		"unknown old name":     {"rename", "nope", "x"},
		"partial old name":     {"rename", "new", "x"}, // only "newer" exists; no partial matching
		"new name taken":       {"rename", "newer", "taken"},
		"same name":            {"rename", "newer", "newer"},
		"reserved new name":    {"rename", "newer", "list"},
		"invalid new name":     {"rename", "newer", "a/b"},
		"wrong argument count": {"rename", "newer"},
	}
	for name, args := range cases {
		if code, _, _ := switchCmd(t, args...); code == 0 {
			t.Errorf("%s: expected failure", name)
		}
	}
	aliases, _ = loadAliases()
	if len(aliases) != 2 || aliases["newer"] != dir || aliases["taken"] != other {
		t.Fatalf("failed renames changed aliases: %v", aliases)
	}
}

func TestListFilter(t *testing.T) {
	dir := setup(t)
	for _, alias := range []string{"web", "website", "MyWebApp", "api"} {
		switchCmd(t, "add", dir, alias)
	}
	names := func(out string) string {
		var got []string
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			got = append(got, strings.Fields(line)[0])
		}
		return strings.Join(got, " ")
	}

	cases := map[string]string{
		"web": "MyWebApp web website", // contains, ignoring case; an exact match doesn't hide others
		"API": "api",
		"app": "MyWebApp",
		"":    "MyWebApp api web website",
	}
	for filter, want := range cases {
		code, out, errOut := switchCmd(t, "list", filter)
		if code != 0 || names(out) != want {
			t.Errorf("list %q: code %d, got %q, want %q (stderr %q)", filter, code, names(out), want, errOut)
		}
	}

	if _, out, _ := switchCmd(t, "ls", "site"); names(out) != "website" {
		t.Errorf("ls site: got %q", out)
	}
	if code, _, errOut := switchCmd(t, "list", "zzz"); code == 0 || !strings.Contains(errOut, `no aliases match "zzz"`) {
		t.Errorf("no match: code %d, stderr %q", code, errOut)
	}
	if code, _, _ := switchCmd(t, "list", "a", "b"); code == 0 {
		t.Error("list with two filters should fail")
	}
}
