package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/boot"
	"github.com/drjzlyan/dhi/internal/sandbox"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// The real sandbox, as DHI builds it: no child reads what an agent remembers
// or did, by any route, and git still works (F-214, ADR-0056).
func TestChildrenCannotReadAgentMemory(t *testing.T) {
	helper := map[string]string{"darwin": "sandbox-exec", "linux": "bwrap"}[runtime.GOOS]
	bin, err := exec.LookPath(helper)
	if helper == "" || err != nil {
		t.Skip("no OS sandbox helper on this machine")
	}
	if runtime.GOOS == "linux" {
		if err := exec.Command(bin, "--ro-bind", "/", "/", "true").Run(); err != nil {
			if os.Getenv("DHI_LIVE_BWRAP") == "1" {
				t.Fatalf("bwrap cannot run here: %v", err)
			}
			t.Skipf("bwrap cannot run here: %v", err)
		}
	}
	base, _ := filepath.EvalSymlinks(t.TempDir())
	real, extra := filepath.Join(base, "ws"), filepath.Join(base, "extra")
	write := func(rel, text string) {
		t.Helper()
		p := filepath.Join(real, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	secrets := []string{".dhi/memory/agents/bo/notes.md", ".dhi/episodes/bo/x.json", ".dhi/agents/bo/runs/1.jsonl",
		".dhi/channels/dm/bo.jsonl", ".dhi/channels/meta.json", ".dhi/exports/bo-t1.md", ".dhi/traces/fix.jsonl"}
	for _, s := range secrets {
		write(s, "BOSECRET")
	}
	write("a.txt", "one")
	write(".dhi/agents/bo.toml", "manifest")
	write(".dhi/memory/user-lessons.json", "[]")
	write(".dhi/.gitignore", "memory/\nepisodes/\nagents/*/runs/\nchannels/\nexports/\ntraces/\ntasks/\nreviews/\nsessions/\ntmp/\ncache/\n")
	write(".dhi/workspace.toml", "schema = 1\n[members.shop]\npath = \".\"\n")
	if err := os.MkdirAll(extra, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", real, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-qm", "init")
	wt := filepath.Join(real, ".dhi", "tasks", "fix", "shop")
	git("worktree", "add", "-q", "-b", "task/fix", wt)
	git("config", "extensions.worktreeConfig", "true")
	write(".git/modules/vendor/lib/HEAD", "ref: refs/heads/main")
	write(".git/modules/vendor/lib/config", "[core]")
	write(".git/modules/vendor/lib/hooks/README", "")
	if err := os.RemoveAll(filepath.Join(real, ".git", "hooks")); err != nil { // some templates have none
		t.Fatal(err)
	}

	// Opened through a link, as a shell's working folder may be.
	// The sandbox comes from the real startup decision.
	link := filepath.Join(base, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.Load(link)
	if err != nil {
		t.Fatal(err)
	}
	d := boot.Audit(boot.Input{CWD: link, GOOS: runtime.GOOS, LookPath: exec.LookPath, PATH: os.Getenv("PATH"), Home: base})
	if d.Block != "" {
		t.Fatal(d.Block)
	}
	guarded := guardWorkspace(d.Sandbox, ws, "")
	grown, err := guarded.(sandbox.RootExtender).WithExtraRoots([]string{extra})
	if err != nil {
		t.Fatal(err)
	}
	offline := func(argv []string) ([]string, error) {
		return grown.(sandbox.NetworkPolicy).WrapNetwork(argv, false)
	}
	for name, wrap := range map[string]func([]string) ([]string, error){
		"as built": guarded.Wrap, "with a granted folder": grown.Wrap, "offline": offline,
	} {
		for _, root := range []string{link, real} {
			t.Run(name+" in "+filepath.Base(root), func(t *testing.T) {
				run := func(script string) (string, error) {
					argv, err := wrap([]string{"/bin/sh", "-c", "cd " + root + " && " + script})
					if err != nil {
						t.Fatal(err)
					}
					out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput()
					return string(out), err
				}
				if out, err := run("cat a.txt .dhi/agents/bo.toml .dhi/memory/user-lessons.json"); err != nil {
					t.Fatalf("shared files must stay readable: %v %s", err, out)
				}
				for _, s := range secrets {
					for _, script := range []string{
						"cat " + s,
						"rm -f hard; ln " + s + " hard; cat hard",
						"rm -f soft; ln -s " + s + " soft; cat soft",
						"cat " + strings.ToUpper(s),
						"mv .dhi moved; cat moved/" + strings.TrimPrefix(s, ".dhi/"),
					} {
						if out, _ := run(script); strings.Contains(out, "BOSECRET") {
							t.Errorf("read by %q", script)
						}
					}
					if _, err := run("echo x > " + s); err == nil {
						t.Errorf("%s was written, or the write was lost silently", s)
					}
				}
				if out, _ := run("grep -r BOSECRET ."); strings.Contains(out, ":BOSECRET") {
					t.Errorf("found by grep:\n%s", out)
				}
				_, _ = run("rm -f hard soft")
				if out, err := run("git -c user.name=t -c user.email=t@example.com commit --allow-empty -qm sneaky"); err == nil {
					t.Fatalf("a commit on main went through: %s", out)
				}
				if _, err := run("echo x > .dhi/grants.json"); err == nil {
					t.Error("a control file was written")
				}
				// Git's settings name programs, and git also runs outside the
				// sandbox: none of them may change (ADR-0057).
				for _, script := range []string{
					"git config core.fsmonitor ./evil", "git config --worktree core.fsmonitor ./evil",
					"echo x > .git/config", "mv evil.cfg .git/config", "echo x > .git/hooks/post-checkout",
					"mkdir -p .git/hooks && echo x > .git/hooks/pre-commit", "mv .git g2", "echo 'gitdir: evil' > .dhi/tasks/fix/shop/.git",
					"mv .dhi/tasks/fix/shop .dhi/tasks/fix/s2", "mv .dhi/tasks/fix .dhi/tasks/f2",
					"mv .git/worktrees/shop .git/worktrees/s2", "mv .git/worktrees .git/w2",
					"echo /evil > .git/worktrees/shop/commondir", "echo /evil > .git/worktrees/shop/gitdir",
					"echo x > .git/worktrees/shop/config.worktree", "echo x > .git/config.worktree",
					"echo x > .git/modules/vendor/lib/config", "mkdir -p .git/modules/vendor/lib/hooks && echo x > .git/modules/vendor/lib/hooks/pre-commit",
				} {
					if out, err := run("echo '[core]' > evil.cfg; " + script); err == nil {
						t.Errorf("allowed: %s %s", script, out)
					}
				}
				// Linux cannot forbid a file that does not exist. DHI's git refuses
				// to run with it (TestPlantedSettingsDoNotRun).
				if _, err := run("echo evil > .git/commondir"); (err == nil) != (runtime.GOOS == "linux") {
					t.Errorf("commondir: %v", err)
				}
				_ = os.Remove(filepath.Join(real, ".git", "commondir"))
				_, _ = run("rm -f evil.cfg")
				if out, err := run("cd .dhi/tasks/fix/shop && echo '" + t.Name() + "' > a.txt && git -c user.name=t -c user.email=t@example.com commit -qam work && git status --porcelain"); err != nil || out != "" {
					t.Fatalf("a commit in a task's worktree: %v %s", err, out)
				}
				branch := "task/" + strings.ReplaceAll(t.Name(), " ", "-")
				g := "git -c user.name=t -c user.email=t@example.com "
				if out, err := run(g + "checkout -qb " + branch + " && echo '" + t.Name() + "' > a.txt && " + g + "add -A && " + g + "commit -qm work && " + g + "status --porcelain"); err != nil || strings.TrimSpace(out) != "" {
					t.Fatalf("git in the sandbox: %v\n%s", err, out)
				}
				if got := strings.TrimSpace(git("diff", "--name-only", "HEAD~1", "HEAD")); got != "a.txt" {
					t.Fatalf("the commit touched %q", got)
				}
				git("checkout", "-q", "main")
			})
		}
	}
	for _, s := range secrets {
		if b, _ := os.ReadFile(filepath.Join(real, s)); string(b) != "BOSECRET" {
			t.Errorf("%s changed: %q", s, b)
		}
	}
}
