package gitcore

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The sandbox's git config, read back by git itself: the global identity,
// a folder's own through includeIf, a repo's own on top, and no secrets.
func TestWriteSandboxConfig(t *testing.T) {
	bin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	ctx := context.Background()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := func(name string) string {
		p := filepath.Join(dir, name)
		if out, err := exec.Command(bin, "init", "-q", p).CombinedOutput(); err != nil {
			t.Fatalf("init: %v %s", err, out)
		}
		return p
	}
	plain, work, own := repo("plain"), repo("wo[r]k"), repo("own")
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	job := write("job.cfg", "[user]\n\temail = me@job.example\n")
	user := write("user.cfg", "[user]\n\tname = \"A \\\"B\\\" \\\\C\"\n\temail = me@home.example\n"+
		"[credential]\n\thelper = store\n[url \"https://tok3n@host/\"]\n\tinsteadOf = https://host/\n"+
		"[includeIf \"gitdir:"+dir+"/wo\\\\[r]k/\"]\n\tpath = "+job+"\n")
	env := func(global string) []string {
		return []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + global}
	}
	r := NewRunner(bin, env(user))
	if _, _, err := r.Run(ctx, own, "config", "user.email", "me@repo.example"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "out", "agent-gitconfig")
	got, err := WriteSandboxConfig(ctx, r, path, []string{plain, work, own})
	if err != nil || got != path {
		t.Fatalf("path=%q err=%v", got, err)
	}
	in := NewRunner(bin, env(path)) // what an agent's git sees
	for repo, email := range map[string]string{plain: "me@home.example", work: "me@job.example", own: "me@repo.example"} {
		id, err := ResolveIdentity(ctx, NewRunner(bin, append(env(path), "GIT_DIR="+filepath.Join(repo, ".git"))))
		if err != nil || id.Email != email || id.Name != `A "B" \C` {
			t.Errorf("%s: %+v %v, want %s", filepath.Base(repo), id, err, email)
		}
	}
	if out, _, _ := in.Run(ctx, plain, "config", "--global", "--includes", "--list"); strings.Contains(out, "tok3n") || strings.Contains(out, "credential") {
		t.Fatalf("more than the identity crossed:\n%s", out)
	}

	// Agents commit in linked worktrees, whose git dir is inside the member's.
	if _, _, err := in.Run(ctx, work, "commit", "-q", "--allow-empty", "-m", "x"); err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(dir, "tree")
	if _, _, err := in.Run(ctx, work, "worktree", "add", "-q", tree); err != nil {
		t.Fatal(err)
	}
	if id, err := ResolveIdentity(ctx, NewRunner(bin, append(env(path), "GIT_DIR="+filepath.Join(work, ".git", "worktrees", "tree")))); err != nil || id.Email != "me@job.example" {
		t.Errorf("worktree: %+v %v", id, err)
	}

	// An identity that lives in git's other global file counts too.
	xdg := filepath.Join(dir, "xdg")
	if err := os.MkdirAll(filepath.Join(xdg, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("xdg/git/config", "[user]\n\tname = X\n\temail = x@x.example\n")
	write(".gitconfig", "[core]\n\tpager = cat\n")
	two := NewRunner(bin, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "XDG_CONFIG_HOME=" + xdg})
	if p, err := WriteSandboxConfig(ctx, two, filepath.Join(dir, "two", "c"), []string{plain}); p == "" || err != nil {
		t.Errorf("~/.config/git/config was not read: %q %v", p, err)
	}

	none := NewRunner(bin, env(write("empty.cfg", "")))
	if p, err := WriteSandboxConfig(ctx, none, filepath.Join(dir, "none", "c"), []string{plain}); p != "" || err != nil {
		t.Fatalf("no identity: %q %v", p, err)
	}
}
