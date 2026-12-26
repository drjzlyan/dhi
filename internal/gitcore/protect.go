package gitcore

import (
	"os"
	"path/filepath"
	"strings"
)

// Git runs programs its settings name: hooks, core.fsmonitor, diff and
// filter drivers. DHI and you run git outside the agents' sandbox, so an
// agent must not write those settings, nor swap the .git they come from
// (ADR-0057). Commits, branches and worktrees keep working.

// SettingsPaths are the settings files and hook folders under repo's .git.
func SettingsPaths(repo string) []string {
	git := filepath.Join(repo, ".git")
	if fi, err := os.Stat(git); err != nil || !fi.IsDir() {
		return nil
	}
	dirs := []string{git}
	mods, _ := filepath.Glob(filepath.Join(git, "modules", "*"))
	dirs = append(dirs, mods...)
	var out []string
	for _, d := range dirs {
		for _, n := range []string{"config", "config.lock", "config.worktree", "config.worktree.lock", "hooks"} {
			out = append(out, filepath.Join(d, n))
		}
	}
	return out
}

// PinnedPaths are the existing paths that decide which settings git reads
// for repo and for its worktrees inside areas: the repo's folder and .git,
// each worktree's folder and .git file, and their records. areas are
// folders agents may already write in, so a pin never opens anything.
func PinnedPaths(repo string, areas []string) []string {
	git := filepath.Join(repo, ".git")
	fi, err := os.Lstat(git)
	if err != nil {
		return nil
	}
	out := []string{repo, git}
	if !fi.IsDir() {
		return out
	}
	recs, _ := filepath.Glob(filepath.Join(git, "worktrees", "*"))
	if len(recs) > 0 {
		out = append(out, filepath.Join(git, "worktrees"))
	}
	for _, rec := range recs {
		out = append(out, rec)
		for _, n := range []string{"commondir", "gitdir", "config.worktree"} {
			if _, err := os.Lstat(filepath.Join(rec, n)); err == nil {
				out = append(out, filepath.Join(rec, n))
			}
		}
		b, err := os.ReadFile(filepath.Join(rec, "gitdir"))
		if err != nil {
			continue
		}
		dot := strings.TrimSpace(string(b)) // <worktree>/.git
		real, err := filepath.EvalSymlinks(filepath.Dir(dot))
		if err != nil || filepath.Base(dot) != ".git" {
			continue
		}
		for _, area := range areas { // each name an area goes by
			base, err := filepath.EvalSymlinks(area)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(base, real)
			parts := strings.Split(rel, string(filepath.Separator))
			if err != nil || len(parts) < 2 || parts[0] == ".." {
				continue
			}
			at := area
			for _, part := range parts {
				at = filepath.Join(at, part)
				out = append(out, at)
			}
			if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil {
				out = append(out, filepath.Join(at, ".git"))
			}
		}
	}
	return out
}

// quietSubmodules keeps DHI's status and diff out of submodules: git would
// run a status in each, under settings an agent can write. The flag beats
// .gitmodules, which a config entry does not.
func quietSubmodules(args []string) []string {
	if len(args) == 0 || (args[0] != "status" && args[0] != "diff") {
		return args
	}
	return append([]string{args[0], "--ignore-submodules=dirty"}, args[1:]...)
}
