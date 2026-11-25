package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// repoFor returns the repo a path belongs to, or "" when it is outside every
// repo under the code directory.
func repoFor(path string, env Env) string {
	if path == "" || !filepath.IsAbs(path) {
		return ""
	}
	path = filepath.Clean(path)
	if within(path, env.ChezmoiDir) {
		return "dotfiles"
	}
	if !within(path, env.CodeDir) || path == filepath.Clean(env.CodeDir) {
		return ""
	}
	rel, err := filepath.Rel(env.CodeDir, path)
	if err != nil {
		return ""
	}
	top, _, _ := strings.Cut(rel, string(filepath.Separator))
	if top == "" || strings.HasPrefix(top, ".") {
		return ""
	}
	dir := filepath.Join(env.CodeDir, top)
	info, err := os.Stat(filepath.Join(dir, ".git"))
	switch {
	case err != nil:
		return ""
	case info.IsDir():
		return top
	default:
		// A worktree of a hidden repo such as .map is skipped like the repo itself.
		if repo := worktreeRepo(filepath.Join(dir, ".git")); !strings.HasPrefix(repo, ".") {
			return repo
		}
		return ""
	}
}

// worktreeRepo reads a worktree's .git file ("gitdir: <repo>/.git/worktrees/<name>")
// and returns the main repo's directory name.
func worktreeRepo(gitFile string) string {
	b, err := os.ReadFile(gitFile)
	if err != nil {
		return ""
	}
	gitdir, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return ""
	}
	gitdir = strings.TrimSpace(gitdir)
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(filepath.Dir(gitFile), gitdir)
	}
	// <repo>/.git/worktrees/<name> -> <repo>
	common := filepath.Dir(filepath.Dir(filepath.Clean(gitdir)))
	if filepath.Base(common) != ".git" {
		return ""
	}
	return filepath.Base(filepath.Dir(common))
}

func within(path, dir string) bool {
	if dir == "" {
		return false
	}
	dir = filepath.Clean(dir)
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// areaFor returns the area whose map file lists repo as "- `repo`", or repo.
func areaFor(repo, codeDir string) string {
	files, _ := filepath.Glob(filepath.Join(codeDir, ".map", "*.md"))
	prefix := "- `" + repo + "`"
	for _, f := range files {
		switch strings.ToUpper(filepath.Base(f)) {
		case "AGENTS.MD", "CLAUDE.MD", "README.MD":
			continue
		}
		if listsRepo(f, prefix) {
			return strings.TrimSuffix(filepath.Base(f), ".md")
		}
	}
	return repo
}

func listsRepo(file, prefix string) bool {
	fh, err := os.Open(file)
	if err != nil {
		return false
	}
	defer func() { _ = fh.Close() }()
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), prefix) {
			return true
		}
	}
	return false
}

func nameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// cleanName fits s to herdr's [a-z][a-z0-9_-]{0,31}, leaving room for "-N".
func cleanName(s string) string {
	b := []byte(strings.ToLower(s))
	for i, c := range b {
		if !nameByte(c) {
			b[i] = '-'
		}
	}
	out := strings.TrimLeftFunc(string(b), func(r rune) bool { return r < 'a' || r > 'z' })
	if len(out) > 29 {
		out = out[:29]
	}
	return out
}
