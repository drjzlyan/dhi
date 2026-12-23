package clirun

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// codexTrustArgs keeps DHI's runs out of the user's codex config (F-199).
// `codex exec` trusts a folder it has not seen and saves that under the
// main repo, so the user's own codex would load that repo's config without
// asking from then on. Trusting the folder for this run alone gives codex
// the same answer and it saves nothing (checked on 0.167.0). When the user
// already decided about the folder or its repo, codex saves nothing either
// and that decision stands.
func codexTrustArgs(workdir string) []string {
	if workdir == "" {
		return nil
	}
	dir := filepath.Clean(workdir)
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	decided := codexDecided()
	for _, d := range []string{filepath.Clean(workdir), dir, mainRepo(dir)} {
		if decided[d] {
			return nil
		}
	}
	return []string{"-c", "projects={" + tomlString(dir) + `={trust_level="trusted"}}`}
}

// codexDecided lists the folders the user's codex config has a trust level
// for. An unreadable config is codex's to report: it will not start.
func codexDecided() map[string]bool {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		home = filepath.Join(h, ".codex")
	}
	var cfg struct {
		Projects map[string]struct {
			Trust string `toml:"trust_level"`
		} `toml:"projects"`
	}
	if _, err := toml.DecodeFile(filepath.Join(home, "config.toml"), &cfg); err != nil {
		return nil
	}
	out := map[string]bool{}
	for dir, p := range cfg.Projects {
		if p.Trust != "" {
			out[dir] = true
		}
	}
	return out
}

// mainRepo is the repository dir belongs to; for a linked worktree the one
// it was cut from. dir itself outside a repository.
func mainRepo(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		git := filepath.Join(d, ".git")
		if st, err := os.Stat(git); err == nil {
			if st.IsDir() {
				return d
			}
			// A linked worktree's .git file: "gitdir: <main>/.git/worktrees/<name>".
			b, _ := os.ReadFile(git) // unreadable: treated as its own repo
			link := strings.TrimSpace(strings.TrimPrefix(string(b), "gitdir:"))
			if common := filepath.Dir(filepath.Dir(link)); filepath.Base(common) == ".git" {
				return filepath.Dir(common)
			}
			return d
		}
		if d == filepath.Dir(d) {
			return dir
		}
	}
}
