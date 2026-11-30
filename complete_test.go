package main

import (
	"strings"
	"testing"
)

// completions returns the values from "switch __complete args...".
func completions(t *testing.T, args ...string) []string {
	t.Helper()
	code, out, errOut := switchCmd(t, append([]string{"__complete"}, args...)...)
	if code != 0 {
		t.Fatalf("__complete %v failed: %s", args, errOut)
	}
	var values []string
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if fields := strings.Split(line, "\t"); len(fields) == 3 {
			values = append(values, fields[0]+":"+fields[1])
		}
	}
	return values
}

func TestComplete(t *testing.T) {
	dir := setup(t)
	for _, alias := range []string{"web", "website", "my-project", "api"} {
		switchCmd(t, "add", dir, alias)
	}

	cases := []struct {
		args []string
		want string
	}{
		{[]string{""}, "command:add command:list command:remove command:rename command:prune command:init alias:api alias:my-project alias:web alias:website"},
		{[]string{"we"}, "alias:web alias:website"},
		{[]string{"web"}, "alias:web alias:website"}, // completion offers both, unlike switching
		{[]string{"proj"}, "alias:my-project"},       // substring match
		{[]string{"a"}, "command:add alias:api"},
		{[]string{"rm", "w"}, "alias:web alias:website"},
		{[]string{"rename", "proj"}, "alias:my-project"},
		{[]string{"list", "site"}, "alias:website"},
		{[]string{"remove", ""}, "alias:api alias:my-project alias:web alias:website"},
		{[]string{"init", "z"}, "value:zsh"},
		{[]string{"prune", ""}, "value:--dry-run"},
		{[]string{"add", "x"}, ""}, // directories are completed by the shell
		{[]string{"web", "x"}, ""}, // nothing after an alias
		{[]string{"nope"}, ""},
	}
	for _, c := range cases {
		got := strings.Join(completions(t, c.args...), " ")
		if got != c.want {
			t.Errorf("__complete %q\n got: %s\nwant: %s", c.args, got, c.want)
		}
	}
}

func TestCompleteDescriptionsUseTilde(t *testing.T) {
	setup(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	switchCmd(t, "add", home, "home")

	_, out, _ := switchCmd(t, "__complete", "ho")
	if strings.TrimSpace(out) != "alias\thome\t~" {
		t.Errorf("got %q", out)
	}
}
