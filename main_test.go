package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeHerdr records renames and refuses names in taken.
type fakeHerdr struct {
	current string
	taken   map[string]bool
	getErr  error
	renames []string
	gets    int
}

func (f *fakeHerdr) Name(string) (string, error) {
	f.gets++
	return f.current, f.getErr
}

func (f *fakeHerdr) Rename(_, name string) error {
	f.renames = append(f.renames, name)
	if f.taken[name] {
		return errNameTaken
	}
	f.current = name
	return nil
}

// sandbox builds a fake code directory. Repo and area names are invented.
func sandbox(t *testing.T) (Env, *fakeHerdr) {
	t.Helper()
	root := t.TempDir()
	code := filepath.Join(root, "Code")
	write(t, filepath.Join(code, ".map", "infra.md"), "# Infra\n\n- `stacks` — containers.\n")
	write(t, filepath.Join(code, ".map", "AGENTS.md"), "- `loner` — decoy: AGENTS.md is not an area.\n")
	for _, r := range []string{"stacks", "loner", "Upper.Case", "9lives"} {
		mkdir(t, filepath.Join(code, r, ".git"))
	}
	// A worktree beside its repo, in the shape `git worktree add` leaves.
	mkdir(t, filepath.Join(code, "stacks", ".git", "worktrees", "wt"))
	write(t, filepath.Join(code, "stacks-wt", ".git"), "gitdir: "+filepath.Join(code, "stacks", ".git", "worktrees", "wt")+"\n")
	mkdir(t, filepath.Join(code, "plain"))
	mkdir(t, filepath.Join(code, ".hidden", ".git", "worktrees", "h"))
	write(t, filepath.Join(code, "hidden-wt", ".git"), "gitdir: "+filepath.Join(code, ".hidden", ".git", "worktrees", "h")+"\n")
	h := &fakeHerdr{taken: map[string]bool{}}
	return Env{
		PaneID:     "w1:p1",
		CodeDir:    code,
		ChezmoiDir: filepath.Join(root, "chezmoi"),
		StateDir:   filepath.Join(root, "state"),
		Herdr:      h,
	}, h
}

func write(t *testing.T, path, body string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func fire(t *testing.T, env Env, payload map[string]any) {
	t.Helper()
	if _, ok := payload["session_id"]; !ok {
		payload["session_id"] = "s1"
	}
	b, _ := json.Marshal(payload)
	if code := run(strings.NewReader(string(b)), env); code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
}

func wantRenames(t *testing.T, h *fakeHerdr, want ...string) {
	t.Helper()
	if len(h.renames) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(h.renames, want) {
		t.Fatalf("renames = %q, want %q", h.renames, want)
	}
}

func TestAreaName(t *testing.T) {
	env, h := sandbox(t)
	fire(t, env, map[string]any{"hook_event_name": "CwdChanged", "new_cwd": filepath.Join(env.CodeDir, "stacks", "sub")})
	wantRenames(t, h, "infra")
}

func TestSuffixWhenTaken(t *testing.T) {
	env, h := sandbox(t)
	h.taken["infra"], h.taken["infra-2"] = true, true
	fire(t, env, map[string]any{"cwd": filepath.Join(env.CodeDir, "stacks")})
	wantRenames(t, h, "infra", "infra-2", "infra-3")
}

func TestWorktreeResolvesToMainRepo(t *testing.T) {
	env, h := sandbox(t)
	fire(t, env, map[string]any{"new_cwd": filepath.Join(env.CodeDir, "stacks-wt", "x")})
	wantRenames(t, h, "infra")
}

func TestUnmappedRepoUsesCleanedRepoName(t *testing.T) {
	for path, want := range map[string]string{
		"loner/a.txt":     "loner", // listed only in AGENTS.md, which is not an area
		"Upper.Case/b.go": "upper-case",
		"9lives":          "lives",
	} {
		env, h := sandbox(t)
		fire(t, env, map[string]any{"tool_input": map[string]any{"file_path": filepath.Join(env.CodeDir, path)}})
		wantRenames(t, h, want)
	}
}

func TestChezmoiSourceIsDotfiles(t *testing.T) {
	env, h := sandbox(t)
	fire(t, env, map[string]any{"cwd": filepath.Join(env.ChezmoiDir, "dot_config")})
	wantRenames(t, h, "dotfiles")
}

func TestExistingNameIsKeptAndMarked(t *testing.T) {
	env, h := sandbox(t)
	h.current = "reviewer"
	p := map[string]any{"cwd": filepath.Join(env.CodeDir, "stacks")}
	fire(t, env, p)
	fire(t, env, p)
	wantRenames(t, h)
	if h.gets != 1 {
		t.Fatalf("herdr asked %d times, want 1: the marker should stop later events", h.gets)
	}
}

func TestFirstRepoWins(t *testing.T) {
	env, h := sandbox(t)
	fire(t, env, map[string]any{"cwd": filepath.Join(env.CodeDir, "stacks")})
	fire(t, env, map[string]any{"cwd": filepath.Join(env.CodeDir, "loner")})
	wantRenames(t, h, "infra")
}

func TestNewSessionInNamedPaneKeepsName(t *testing.T) {
	// /clear starts a new session_id in the same process; herdr keeps the name.
	env, h := sandbox(t)
	fire(t, env, map[string]any{"cwd": filepath.Join(env.CodeDir, "stacks")})
	fire(t, env, map[string]any{"session_id": "s2", "cwd": filepath.Join(env.CodeDir, "loner")})
	wantRenames(t, h, "infra")
}

func TestResumedSessionIsNamedAgain(t *testing.T) {
	env, h := sandbox(t)
	stacks := filepath.Join(env.CodeDir, "stacks")
	fire(t, env, map[string]any{"cwd": stacks})
	h.current = "" // the process exited and herdr cleared the name
	fire(t, env, map[string]any{"hook_event_name": "SessionStart", "cwd": env.CodeDir})
	fire(t, env, map[string]any{"hook_event_name": "CwdChanged", "new_cwd": stacks})
	wantRenames(t, h, "infra", "infra")
}

func TestRetriesAfterHerdrError(t *testing.T) {
	// At SessionStart herdr may not have detected the agent yet.
	env, h := sandbox(t)
	h.getErr = os.ErrNotExist
	p := map[string]any{"cwd": filepath.Join(env.CodeDir, "stacks")}
	fire(t, env, p)
	h.getErr = nil
	fire(t, env, p)
	wantRenames(t, h, "infra")
}

func TestIgnored(t *testing.T) {
	env, h := sandbox(t)
	stacks := filepath.Join(env.CodeDir, "stacks")
	fire(t, env, map[string]any{"agent_id": "a1", "cwd": stacks})
	fire(t, env, map[string]any{"cwd": env.CodeDir})
	fire(t, env, map[string]any{"cwd": filepath.Join(env.CodeDir, "plain")})
	fire(t, env, map[string]any{"cwd": filepath.Join(env.CodeDir, ".map")})
	fire(t, env, map[string]any{"cwd": filepath.Join(env.CodeDir, "hidden-wt")})
	fire(t, env, map[string]any{"cwd": "/elsewhere/stacks"})
	fire(t, env, map[string]any{"cwd": "relative/stacks"})
	fire(t, env, map[string]any{"session_id": "", "cwd": stacks})
	outside := env
	outside.PaneID = ""
	fire(t, outside, map[string]any{"cwd": stacks})
	if code := run(strings.NewReader("not json"), env); code != 0 {
		t.Fatalf("bad JSON: exit %d", code)
	}
	wantRenames(t, h)
	if h.gets != 0 {
		t.Fatalf("herdr asked %d times, want 0", h.gets)
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"homelab":                            "homelab",
		"jasonmatthew.dev":                   "jasonmatthew-dev",
		"3d-printing":                        "d-printing",
		"123":                                "",
		"a-very-long-repository-name-indeed": "a-very-long-repository-name-i",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}
