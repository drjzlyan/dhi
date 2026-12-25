package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/behavior"
	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/agentkit/untrusted"
	"github.com/drjzlyan/dhi/internal/agentkit/verifyplan"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// InitiativeTurn is a read-only turn nobody typed (F-210). With tests DHI
// runs the members' tests first; the agent itself still runs no command.
func (r *Runtime) InitiativeTurn(ctx context.Context, agentID string, trigger bus.Message, mode, request string, tests bool) error {
	if mode == behavior.ModePlan && r.cfg.Approvals != nil {
		for _, a := range r.cfg.Approvals.List() {
			if a.Scope == tools.AccessPlan+agentID {
				r.notice(trigger, agentID, "my last plan still waits for your answer, so I made no new one")
				return nil
			}
		}
	}
	r.mu.Lock()
	e, ok := r.agents[agentID]
	r.mu.Unlock()
	if tests && ok && e.cli.ReadOnlyOK { // else the turn below refuses, by name
		request += "\n\nTest results. " + untrusted.Rule + "\n" + untrusted.Wrap("tests", r.testMembers(ctx))
	}
	return r.ReadOnlyTurn(ctx, agentID, trigger, mode, request)
}

// testMembers runs every member's tests and says how each went.
func (r *Runtime) testMembers(ctx context.Context) string {
	if r.cfg.WS == nil || r.cfg.Run == nil || r.cfg.Git == nil {
		return "The tests could not run: DHI has no git or no command runner here."
	}
	// Copies left by a DHI that quit in the middle of a test run.
	old, _ := filepath.Glob(filepath.Join(r.cfg.WS.Root, workspace.DirTmp, "check-*"))
	for _, d := range old {
		if fi, err := os.Stat(d); err == nil && time.Since(fi.ModTime()) > 2*time.Hour {
			_ = os.RemoveAll(d)
		}
	}
	var out []string
	for _, m := range r.cfg.WS.Members() {
		_ = r.cfg.Git.Prune(ctx, m.Path)
		out = append(out, m.Name+": "+r.testMember(ctx, m))
	}
	return strings.Join(out, "\n\n")
}

// testMember tests the last commit in a throwaway worktree, offline: what
// tests write lands there, never in the checkout the human works in. It
// installs nothing, because installs need a yes.
func (r *Runtime) testMember(ctx context.Context, m workspace.Member) (result string) {
	base := filepath.Join(r.cfg.WS.Root, workspace.DirTmp)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "not run: " + err.Error()
	}
	tmp, err := os.MkdirTemp(base, "check-")
	if err != nil {
		return "not run: " + err.Error()
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	dir := filepath.Join(tmp, filepath.Base(m.Path))
	// No hooks: a repo's post-checkout hook would run outside the sandbox.
	if _, _, err := r.cfg.Git.Run(ctx, m.Path, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", dir, "HEAD"); err != nil {
		return "not run: no copy of the last commit could be made: " + err.Error()
	}
	defer func() {
		if err := r.cfg.Git.WorktreeRemove(context.WithoutCancel(ctx), m.Path, dir, true); err != nil {
			result += "\n(the copy was not removed cleanly: " + err.Error() + ")"
		}
	}()
	targets := verifyplan.Plan(dir, verifyplan.Override{Argv: m.Verify, Set: m.VerifySet})
	if len(targets) == 0 {
		return "no test command found"
	}
	var out []string
	for _, t := range targets {
		cmd := strings.Join(t.Test, " ")
		vt := verifyTarget{dir: t.Dir, argv: t.Test, plan: t}
		if res, ok := r.ensureTools(ctx, "", vt); !ok {
			out = append(out, "`"+cmd+"` not run: "+res.tail)
			continue
		}
		if len(t.Prepare) > 0 {
			out = append(out, fmt.Sprintf("`%s` not run: `%s` has to install dependencies first, and that needs the human's yes",
				cmd, strings.Join(t.Prepare[0], " ")))
			continue
		}
		text, err := r.cfg.Run.Run(ctx, t.Dir, t.Test, false)
		switch tail := tailLines(text, 40); {
		case err == nil:
			out = append(out, "`"+cmd+"` passed")
		case envFailure(text + "\n" + err.Error()):
			out = append(out, "`"+cmd+"` could not run here: "+tail+"\n"+err.Error())
		default:
			out = append(out, "`"+cmd+"` FAILED:\n"+tail+"\n"+err.Error())
		}
	}
	return strings.Join(out, "\n")
}
