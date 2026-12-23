package clirun

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexTrustsAFolderForTheRunOnly(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, repo, tree := filepath.Join(root, "home"), filepath.Join(root, "repo"), filepath.Join(root, "tree")
	for _, a := range [][]string{
		{"init", "-q", repo},
		{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "x"},
		{"-C", repo, "worktree", "add", "-q", tree},
	} {
		if out, err := exec.Command("git", a...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", a, err, out)
		}
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", home)
	config := func(s string) {
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{repo, tree} {
		config("[projects.\"/elsewhere\"]\ntrust_level = \"trusted\"\n")
		if got := strings.Join(codexTrustArgs(dir), " "); got != fmt.Sprintf(`-c projects={%q={trust_level="trusted"}}`, dir) {
			t.Errorf("%s: %q", dir, got)
		}
		// The user's own answer about the repo covers its worktrees.
		config(fmt.Sprintf("[projects.%q]\ntrust_level = \"untrusted\"\n", repo))
		if got := codexTrustArgs(dir); got != nil {
			t.Errorf("%s: the user's decision was overruled: %q", dir, got)
		}
	}
}
