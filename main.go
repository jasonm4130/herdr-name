// Command herdr-name is a Claude Code hook that names the session's herdr pane
// after the area or repo it first works in, so other sessions can find it with
// `herdr agent list` and message it with `herdr agent prompt <name>`.
//
// Wire it to SessionStart, UserPromptSubmit, CwdChanged and PostToolUse on
// file edits. Each event offers a path: the new working directory, the edited
// file, or the session's cwd. The first path inside a repo names the pane:
//
//   - The repo comes from the first directory under the code directory
//     (~/Code). A worktree whose .git is a file resolves to its main repo. The
//     chezmoi source directory counts as the repo "dotfiles".
//   - The name is the area file in <code>/.map/<area>.md whose list has a line
//     "- `<repo>`", or the repo name when no area lists it.
//   - A taken name gets a suffix: homelab, homelab-2, homelab-3.
//
// A pane that already has a name, set by hand, by `herdr agent start`, or by an
// earlier event, is left alone, so the first name sticks. Subagent and teammate
// tool calls (agent_id set) share the lead's pane and are ignored. Every
// failure exits 0 with no output: stdout from SessionStart and
// UserPromptSubmit would land in the session's context.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var (
	version = "dev"
	commit  = ""
	date    = ""
)

// Payload holds the hook input fields this tool reads. Every one is optional.
type Payload struct {
	HookEventName string `json:"hook_event_name"`
	SessionID     string `json:"session_id"`
	AgentID       string `json:"agent_id"`
	Cwd           string `json:"cwd"`
	NewCwd        string `json:"new_cwd"`
	ToolInput     struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
	} `json:"tool_input"`
}

// Env is everything run reads from outside the payload, so tests can swap it.
type Env struct {
	PaneID     string // HERDR_PANE_ID; empty outside herdr
	CodeDir    string // where repos live
	ChezmoiDir string // the chezmoi source, named "dotfiles"
	StateDir   string // per-session markers that stop further work
	Herdr      Herdr
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Printf("herdr-name %s %s %s\n", version, commit, date)
		return
	}
	os.Exit(run(os.Stdin, defaultEnv()))
}

func defaultEnv() Env {
	home, _ := os.UserHomeDir()
	env := Env{
		CodeDir:    getenv("HERDR_NAME_CODE_DIR", filepath.Join(home, "Code")),
		ChezmoiDir: getenv("HERDR_NAME_CHEZMOI_DIR", filepath.Join(home, ".local", "share", "chezmoi")),
	}
	if os.Getenv("HERDR_ENV") == "1" {
		env.PaneID = os.Getenv("HERDR_PANE_ID")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	env.StateDir = filepath.Join(cache, "herdr-name")
	env.Herdr = cliHerdr{bin: getenv("HERDR_BIN_PATH", "herdr")}
	return env
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// run always returns 0: naming a pane is never worth blocking a session.
func run(stdin io.Reader, env Env) (code int) {
	defer func() {
		if recover() != nil {
			code = 0
		}
	}()
	if env.PaneID == "" || env.Herdr == nil {
		return 0
	}
	var p Payload
	if err := json.NewDecoder(stdin).Decode(&p); err != nil {
		return 0
	}
	if p.AgentID != "" || p.SessionID == "" {
		return 0
	}
	marker := filepath.Join(env.StateDir, safe(env.PaneID)+"-"+safe(p.SessionID))
	if p.HookEventName == "SessionStart" {
		// A resumed session (claude --continue) keeps its session id, but herdr
		// cleared the name when the previous process exited.
		_ = os.Remove(marker)
	} else if _, err := os.Stat(marker); err == nil {
		return 0
	}
	repo := repoFor(candidatePath(p), env)
	if repo == "" {
		return 0
	}
	base := cleanName(areaFor(repo, env.CodeDir))
	if base == "" {
		return 0
	}
	if nameSet(env, base) {
		_ = os.MkdirAll(env.StateDir, 0o755)
		_ = os.WriteFile(marker, nil, 0o644)
	}
	return 0
}

// candidatePath picks the path this event says the session is working in.
func candidatePath(p Payload) string {
	for _, s := range []string{p.NewCwd, p.ToolInput.FilePath, p.ToolInput.NotebookPath, p.Cwd} {
		if s != "" {
			return s
		}
	}
	return ""
}

// nameSet reports whether the pane now has a name, giving it base (or the
// next free suffix) when it has none. False means try again on a later event.
func nameSet(env Env, base string) bool {
	current, err := env.Herdr.Name(env.PaneID)
	if err != nil {
		return false
	}
	if current != "" {
		return true
	}
	for i := 1; i <= 9; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		switch err := env.Herdr.Rename(env.PaneID, name); err {
		case nil:
			return true
		case errNameTaken:
			continue
		default:
			// The agent may not be detected yet at SessionStart.
			return false
		}
	}
	return false
}

func safe(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !nameByte(c) && (c < 'A' || c > 'Z') {
			b[i] = '_'
		}
	}
	return string(b)
}
