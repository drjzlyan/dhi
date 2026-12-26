package gitcore

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Git runs programs its settings name: hooks, core.fsmonitor, diff and
// filter drivers. DHI and you run git outside the agents' sandbox, so an
// agent must not write those settings, nor swap the .git they come from
// (ADR-0057). Commits, branches and worktrees keep working.

// SettingsPaths are the settings files and hook folders under repo's .git,
// and commondir, which a checkout never has and which would send git
// elsewhere for them. They need not exist.
func SettingsPaths(repo string) []string {
	git := filepath.Join(repo, ".git")
	if fi, err := os.Stat(git); err != nil || !fi.IsDir() {
		return nil
	}
	dirs := []string{git}
	// A submodule's folder is its name, which may hold slashes.
	_ = filepath.WalkDir(filepath.Join(git, "modules"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if n := d.Name(); n == "objects" || n == "refs" || n == "logs" || n == "hooks" {
			return fs.SkipDir
		}
		if _, err := os.Stat(filepath.Join(p, "HEAD")); err == nil {
			dirs = append(dirs, p)
		}
		return nil
	})
	var out []string
	for _, d := range dirs {
		for _, n := range []string{"config", "config.lock", "config.worktree", "config.worktree.lock", "commondir", "hooks"} {
			out = append(out, filepath.Join(d, n))
		}
	}
	return out
}

// PinnedPaths are the paths that decide which settings git reads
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
			out = append(out, filepath.Join(rec, n))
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

// FillGaps makes the settings files a repo may lack. Bubblewrap can protect
// only what exists; an empty hooks folder or settings file changes nothing.
func FillGaps(repo string) {
	git := filepath.Join(repo, ".git")
	if fi, err := os.Lstat(git); err != nil || !fi.IsDir() {
		return
	}
	_ = os.MkdirAll(filepath.Join(git, "hooks"), 0o755)
	// Git reads config.worktree only with this extension on.
	b, _ := os.ReadFile(filepath.Join(git, "config"))
	if !strings.Contains(strings.ToLower(string(b)), "worktreeconfig") {
		return
	}
	recs, _ := filepath.Glob(filepath.Join(git, "worktrees", "*"))
	for _, d := range append(recs, git) {
		if f, err := os.OpenFile(filepath.Join(d, "config.worktree"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644); err == nil {
			_ = f.Close()
		}
	}
}

// ownCommonDir finds the checkout dir belongs to. A commondir file in its
// .git is never git's own doing: it redirects git to other settings, so DHI
// refuses to run git there. The env entry holds even if the file appears
// after this check. A linked worktree has both by right and yields nothing.
func ownCommonDir(dir string) (env string, err error) {
	if dir == "" {
		return "", nil
	}
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		git := filepath.Join(d, ".git")
		if fi, serr := os.Lstat(git); serr == nil {
			if !fi.IsDir() {
				return "", nil
			}
			planted := filepath.Join(git, "commondir")
			if _, serr := os.Lstat(planted); serr == nil {
				return "", fmt.Errorf("gitcore: not running git: %s redirects git to other settings and git never makes it here; look at it, then delete it", planted)
			}
			return "GIT_COMMON_DIR=" + git, nil
		}
		if d == filepath.Dir(d) {
			return "", nil
		}
	}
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
