package gitcore

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func scratchRepo(t *testing.T, dir string) func(args ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "protocol.file.allow=always"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-qm", "init")
	return run
}

// DHI's own status and diff must not run a program a submodule's settings
// name, whatever .gitmodules asks for.
func TestStatusStaysOutOfSubmodules(t *testing.T) {
	base := t.TempDir()
	sub, repo, mark := filepath.Join(base, "sub"), filepath.Join(base, "repo"), filepath.Join(base, "ran")
	scratchRepo(t, sub)
	git := scratchRepo(t, repo)
	git("submodule", "add", "-q", sub, "lib")
	git("commit", "-qm", "sub")
	git("config", "-f", ".gitmodules", "submodule.lib.ignore", "none")
	git("-C", "lib", "config", "core.fsmonitor", "touch "+mark+"; false")
	r := NewRunner("git", os.Environ())
	for _, args := range [][]string{{"status", "--porcelain"}, {"diff"}, {"diff", "HEAD"}} {
		if _, _, err := r.Run(context.Background(), repo, args...); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(mark); err == nil {
			t.Fatalf("git %v ran the submodule's program", args)
		}
	}
	git("status", "--porcelain")
	if _, err := os.Stat(mark); err != nil {
		t.Skip("this git does not run it either: nothing to prove")
	}
}

// A pin is mounted writable on Linux, so a record an agent can write must
// never pin a folder outside the areas agents may write in.
func TestPinnedPathsStayInTheirAreas(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	repo, tasks := filepath.Join(base, "repo"), filepath.Join(base, "tasks")
	git := scratchRepo(t, repo)
	wt := filepath.Join(tasks, "fix", "repo")
	git("worktree", "add", "-q", "-b", "x", wt)
	for name, target := range map[string]string{"evil": filepath.Join(base, "private", "deep"), "up": filepath.Join(tasks, "..", "private"), "shallow": filepath.Join(tasks, "fix")} {
		rec := filepath.Join(repo, ".git", "worktrees", name)
		_ = os.MkdirAll(rec, 0o755)
		_ = os.MkdirAll(target, 0o755)
		_ = os.WriteFile(filepath.Join(rec, "gitdir"), []byte(filepath.Join(target, ".git")+"\n"), 0o644)
	}
	got := PinnedPaths(repo, []string{tasks})
	for _, want := range []string{repo, filepath.Join(repo, ".git"), wt, filepath.Join(wt, ".git"), filepath.Join(tasks, "fix"), filepath.Join(repo, ".git", "worktrees", "repo", "commondir")} {
		if !slices.Contains(got, want) {
			t.Errorf("%s is not pinned", want)
		}
	}
	for _, p := range got {
		if rel, _ := filepath.Rel(base, p); rel == "private" || filepath.Dir(rel) == "private" {
			t.Errorf("pinned %s", p)
		}
	}
}
