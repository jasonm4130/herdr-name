# AGENTS.md

A Claude Code hook that names the session's herdr pane after its area or repo. It is one Go binary that reads a hook payload on stdin. README.md covers the rules and install.

## Rules that are easy to break

- **Go standard library only.** No modules in `go.mod` beyond the language version.
- **Fail open and stay silent.** Every path exits 0 with nothing on stdout or stderr. Stdout from SessionStart and UserPromptSubmit lands in the session's context.
- **Never rename a pane that has a name.** Names set by hand or by `herdr agent start` must stay put, and the first name sticks.
- **Ignore `agent_id`.** Subagent and teammate tool calls share the lead's pane.
- **Nothing private in the code or tests.** This repo is public. Repo and area names come from `~/Code/.map` at run time; test fixtures use invented names.
- **Keep it fast.** It runs on every prompt and every file edit until the pane is named. Herdr calls time out after 3 seconds.

## Layout

- `main.go`: the payload, the environment, and the naming flow.
- `resolve.go`: path to repo, repo to area, name cleaning.
- `herdr.go`: the herdr CLI calls behind an interface.
- `main_test.go`: tests, run end to end through `run()` with a fake herdr.

## Checks

```sh
gofmt -l .                  # must print nothing
go vet ./...
go test -race ./...
golangci-lint run ./...
```
