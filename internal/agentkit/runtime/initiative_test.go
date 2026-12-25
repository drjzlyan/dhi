package runtime

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/gitcore"
	"github.com/drjzlyan/dhi/internal/sandbox"
)

// litterRunner stands for tests that write files and then fail or pass.
type litterRunner struct {
	dirs []string
	nets []bool
	err  error
}

func (l *litterRunner) Run(_ context.Context, dir string, _ []string, net bool) (string, error) {
	l.dirs, l.nets = append(l.dirs, dir), append(l.nets, net)
	_ = os.WriteFile(filepath.Join(dir, "litter.txt"), []byte("x"), 0o644)
	return "--- FAIL: TestMoney", l.err
}

// goRepo turns the harness's member into a Go repository with a hook that
// would leave a mark, and an uncommitted edit.
func goRepo(t *testing.T, h *harness) string {
	t.Helper()
	bin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git")
	}
	dir := filepath.Join(h.ws.Root, "api")
	write := func(p, s string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(s), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module api\n\ngo 1.26\n", 0o644)
	for _, a := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=x", "-c", "user.email=x@example.com", "commit", "-qm", "init"}} {
		if out, err := exec.Command(bin, append([]string{"-C", dir}, a...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", a, err, out)
		}
	}
	_ = os.MkdirAll(filepath.Join(dir, ".git", "hooks"), 0o755)
	write(".git/hooks/post-checkout", "#!/bin/sh\ntouch '"+h.ws.Root+"/hook-ran'\n", 0o755)
	write("main.go", "package main // being edited\n", 0o644)
	h.rt.cfg.Git = gitcore.NewRunner(bin, os.Environ())
	return dir
}

func TestInitiativeTestsACopyAndLeavesTheCheckoutAlone(t *testing.T) {
	h := episodeHarness(t)
	dir := goRepo(t, h)
	lr := &litterRunner{err: errors.New("exit status 1")}
	h.rt.cfg.Run = lr
	trig := dmTrigger(t, h, "[autopilot own-check] check")
	if err := h.rt.InitiativeTurn(context.Background(), "scout", trig, "ask", "daily check", true); err != nil {
		t.Fatal(err)
	}
	if len(lr.dirs) != 1 || lr.nets[0] || !strings.HasPrefix(lr.dirs[0], filepath.Join(h.ws.Root, ".dhi", "tmp", "check-")) {
		t.Fatalf("ran in %v, network %v", lr.dirs, lr.nets)
	}
	args := spawnArgs(t, h, 1)
	for _, want := range []string{"MODE: ask", "--disallowedTools", "daily check", "FAILED", "TestMoney", "<untrusted_data source=\"tests\">"} {
		if !strings.Contains(args, want) {
			t.Errorf("the turn lacks %q", want)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(h.ws.Root, ".dhi", "tmp", "check-*")); len(left) != 0 {
		t.Errorf("copies left behind: %v", left)
	}
	if _, err := os.Stat(filepath.Join(dir, "litter.txt")); err == nil {
		t.Error("the tests wrote into the checkout")
	}
	if _, err := os.Stat(filepath.Join(h.ws.Root, "hook-ran")); err == nil {
		t.Error("the repository's hook ran outside the sandbox")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "main.go")); !strings.Contains(string(b), "being edited") {
		t.Error("the human's edit is gone")
	}
	if wt, err := h.rt.cfg.Git.WorktreeList(context.Background(), dir); err != nil || len(wt) != 1 {
		t.Errorf("worktrees = %v, %v", wt, err)
	}
}

func TestInitiativeInstallsNothingToTest(t *testing.T) {
	h := episodeHarness(t)
	dir := goRepo(t, h)
	_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts":{"test":"jest"},"dependencies":{"a":"1"}}`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "package-lock.json"), []byte(`{}`), 0o644)
	for _, a := range [][]string{{"rm", "-q", "--cached", "go.mod"}, {"add", "package.json", "package-lock.json"}, {"-c", "user.name=x", "-c", "user.email=x@example.com", "commit", "-qm", "node"}} {
		if _, _, err := h.rt.cfg.Git.Run(context.Background(), dir, a...); err != nil {
			t.Fatal(err)
		}
	}
	lr := &litterRunner{}
	h.rt.cfg.Run = lr
	if got := h.rt.testMembers(context.Background()); len(lr.dirs) != 0 || !strings.Contains(got, "needs the human's yes") {
		t.Errorf("ran %v; said %q", lr.dirs, got)
	}
}

func TestAWaitingPlanStopsTheNextOne(t *testing.T) {
	h := episodeHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = h.approvals.AskScope(ctx, "scout", tools.AccessPlan+"scout", sandbox.OpRead, "step", "why")
	}()
	for i := 0; len(h.approvals.List()) == 0; i++ {
		if i > 400 {
			t.Fatal("the plan never asked")
		}
		time.Sleep(5 * time.Millisecond)
	}
	trig := dmTrigger(t, h, "[autopilot own-plan] plan")
	if err := h.rt.InitiativeTurn(context.Background(), "scout", trig, "plan", "next step", false); err != nil {
		t.Fatal(err)
	}
	if len(h.approvals.List()) != 1 || hasPrefix(h.bus.History("dm:scout", 0), "my last plan still waits") == nil {
		t.Error("made another plan, or did not say why not")
	}
	cancel()
	<-done
}
