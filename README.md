# switch

**Bookmarks for your terminal.**

Give the folders you use a short name once, then jump to them from anywhere:

```console
$ switch add ~/projects/acme/frontend acme-web
Added acme-web -> ~/projects/acme/frontend

$ switch acme-web
~/projects/acme/frontend $
```

You don't even need the whole name: `switch acme` or `switch web` work too, as
long as only one alias matches. Tab completion shows your aliases along with
the folders they point to.

## Installation

### 1. Install the binary

You need [Go](https://go.dev/dl/) 1.27 or newer.

```sh
go install github.com/Xammie/switch@latest
```

This puts `switch` in `$(go env GOPATH)/bin`, usually `~/go/bin`. Make sure
that folder is in your `PATH`.

<details>
<summary>Build from source instead</summary>

```sh
git clone https://github.com/Xammie/switch.git
cd switch
go install .
```

</details>

### 2. Set up your shell

A program can't change your shell's current folder by itself, so switch
comes with a small shell function that does the `cd` for it. The same line
also turns on tab completion.

**zsh**: add this to `~/.zshrc`:

```sh
eval "$(switch init zsh)"
```

Put it *after* oh-my-zsh or `compinit` is loaded, otherwise tab completion
won't be set up.

**bash**: add this to `~/.bashrc`:

```sh
eval "$(switch init bash)"
```

Then open a new terminal. Bash 3.2 (the version macOS ships) and newer are
supported.

> [!TIP]
> After upgrading switch, open a new terminal or run the `eval` line again so
> your shell picks up the latest shell function.

## Usage

| Command | What it does |
| --- | --- |
| `switch <alias>` | Go to the folder saved as `<alias>` |
| `switch add <dir> <alias>` | Save a folder under an alias |
| `switch list [filter]` | Show your aliases (also: `ls`) |
| `switch rename <old> <new>` | Rename an alias (also: `mv`) |
| `switch remove <alias>` | Delete an alias (also: `rm`) |
| `switch prune [--dry-run]` | Delete aliases whose folder no longer exists |
| `switch init <bash\|zsh>` | Print the shell setup |
| `switch --help` | Show help |
| `switch --version` | Show the version |

### `switch <alias>`

Goes to the folder saved under that alias.

You can type just part of an alias. switch looks for a match in this order and
uses the first step that finds anything:

1. **The exact alias.** With `api` and `api-gateway` saved, `switch api` always goes to `api`.
2. **Aliases that start with what you typed.** `switch api-` goes to `api-gateway`.
3. **Aliases that contain what you typed.** `switch gate` goes to `api-gateway`.

Steps 2 and 3 ignore upper and lower case. If more than one alias matches,
switch stays where you are and shows the options:

```console
$ switch proj
switch: "proj" matches more than one alias:
  project-one  ~/code/project-one
  project-two  ~/code/project-two
```

Without the shell function, `switch <alias>` only prints the folder's path.
That also makes it usable in scripts:

```sh
cp notes.md "$(command switch web)"
```

### `switch add <dir> <alias>`

Saves a folder under an alias. The folder must exist, and relative paths are
saved as full paths, so `switch add . web` saves the folder you're in.

If the alias already exists, it's pointed at the new folder and switch tells
you what it used to be.

An alias can't contain spaces or `/`, can't start with `-`, and can't be one
of switch's own commands (such as `list` or `add`).

### `switch list [filter]`

Shows every alias with its folder, sorted by name. Folders in your home
directory are shown with `~`.

```console
$ switch list
api          ~/projects/acme/api
api-gateway  ~/projects/acme/gateway
web          ~/projects/acme/frontend
```

Add a filter to only show aliases whose name contains it, ignoring case.
Unlike `switch <alias>`, an exact match doesn't hide the others:

```console
$ switch list api
api          ~/projects/acme/api
api-gateway  ~/projects/acme/gateway
```

### `switch rename <old> <new>`

Gives an alias a new name and keeps its folder. You need the exact old name,
and switch won't overwrite an alias that already uses the new name.

### `switch remove <alias>`

Deletes an alias. Only the alias is removed, never the folder. You need the
exact name, so a partial match can't delete the wrong one.

### `switch prune [--dry-run]`

Deletes every alias whose folder no longer exists, and lists what it removed.
Use `--dry-run` (or `-n`) to see what would be removed without changing
anything.

If switch can't check a folder for another reason, such as missing
permissions, it keeps the alias. A folder on a drive that isn't plugged in
looks deleted, though, so run `--dry-run` first if you have aliases on
external drives.

### `switch init <bash|zsh>`

Prints the shell function and tab completion for your shell. You normally
only use it in the `eval` line from [the installation steps](#2-set-up-your-shell).

### Tab completion

Once the shell setup is loaded, press <kbd>Tab</kbd> after:

- `switch` to see your aliases and the commands
- `switch add` to complete a folder
- `switch list`, `switch rename` and `switch remove` to complete an alias name

Completion uses the same partial matching as `switch <alias>`, so
`switch gate<Tab>` completes to `switch api-gateway`.

## Where aliases are stored

Aliases are saved as JSON in `$XDG_CONFIG_HOME/switch/aliases.json`, which
is `~/.config/switch/aliases.json` unless you've set `XDG_CONFIG_HOME`:

```json
{
  "api": "/Users/you/projects/acme/api",
  "web": "/Users/you/projects/acme/frontend"
}
```

You can edit this file by hand, or keep it with your other dotfiles.

## Development

```sh
go test ./...        # run the tests
go run . --help      # try a change without installing it
```

Issues and pull requests are welcome.

## License

switch is released under the [MIT License](LICENSE).
