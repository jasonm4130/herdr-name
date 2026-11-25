# herdr-name

A Claude Code hook that names the session's [herdr](https://herdr.dev) pane after the area or repo it first works in. Other sessions can then find it in `herdr agent list` and message it with `herdr agent prompt <name> "..."`.

Without it, every pane in `herdr agent list` reports the directory Claude Code was launched from, so the only way to tell sessions apart is to read their terminal titles.

## How it names a pane

- **The first repo wins.** Each hook event offers one path: the new directory after a `cd`, a file being edited, or the session's working directory. The first path inside a repo under `~/Code` names the pane, and that name stays for the life of the session.
- **Area before repo.** If a file `~/Code/.map/<area>.md` has a line starting with ``- `<repo>` ``, the pane is named `<area>`. Otherwise it gets the repo name, cleaned to herdr's `[a-z][a-z0-9_-]{0,31}`.
- **Worktrees count as their repo.** A directory whose `.git` is a file resolves to the main repo. The chezmoi source (`~/.local/share/chezmoi`) counts as `dotfiles`.
- **Collisions get a suffix**: `homelab`, `homelab-2`, `homelab-3`.
- **Existing names are kept.** A name set by hand or by `herdr agent start` is never replaced.
- **Subagents are ignored.** Their tool calls carry `agent_id` and share the lead's pane, so they never rename it.
- **It never gets in the way.** Outside herdr (`HERDR_ENV` not `1`) it does nothing. Every error exits 0 with no output.

Once a pane is named, a marker file under the user cache directory stops later events from calling herdr.

## Install

Download a binary from [the latest release](https://github.com/jasonm4130/herdr-name/releases/latest) and check it against `checksums.txt`:

```sh
tar -xzf herdr-name_*_darwin_arm64.tar.gz
install -m 755 herdr-name_*/herdr-name ~/.local/bin/
```

Or build it from source, which needs only a Go toolchain:

```sh
go install github.com/jasonm4130/herdr-name@latest
```

Then register the hook in `~/.claude/settings.json`:

```json
"hooks": {
  "SessionStart":     [ { "hooks": [ { "type": "command", "command": "~/.local/bin/herdr-name", "timeout": 10 } ] } ],
  "UserPromptSubmit": [ { "hooks": [ { "type": "command", "command": "~/.local/bin/herdr-name", "timeout": 10 } ] } ],
  "CwdChanged":       [ { "hooks": [ { "type": "command", "command": "~/.local/bin/herdr-name", "timeout": 10 } ] } ],
  "PostToolUse": [
    { "matcher": "Edit|Write|MultiEdit|NotebookEdit",
      "hooks": [ { "type": "command", "command": "~/.local/bin/herdr-name", "timeout": 10 } ] }
  ]
}
```

## Settings

| Variable | Default |
| --- | --- |
| `HERDR_NAME_CODE_DIR` | `~/Code` |
| `HERDR_NAME_CHEZMOI_DIR` | `~/.local/share/chezmoi` |
| `HERDR_BIN_PATH` | `herdr` on `PATH` (herdr sets this in its panes) |
