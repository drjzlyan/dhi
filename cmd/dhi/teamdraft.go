package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/brief"
	"github.com/drjzlyan/dhi/internal/agentkit/budget"
	"github.com/drjzlyan/dhi/internal/agentkit/clirun"
	"github.com/drjzlyan/dhi/internal/agentkit/library"
	agentkitOrg "github.com/drjzlyan/dhi/internal/agentkit/org"
	agentkitRuntime "github.com/drjzlyan/dhi/internal/agentkit/runtime"
	"github.com/drjzlyan/dhi/internal/agentkit/starter"
	"github.com/drjzlyan/dhi/internal/agentkit/teamgen"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/boot"
	"github.com/drjzlyan/dhi/internal/hostenv"
	"github.com/drjzlyan/dhi/internal/tui/surfaces/wizard"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// bootInput is what the launch audit reads for the workspace at cwd.
func bootInput(cwd, userCfg string) boot.Input {
	return boot.Input{
		CWD:      cwd,
		UserCfg:  userCfg,
		GOOS:     runtime.GOOS,
		LookPath: exec.LookPath,
		PATH:     hostenv.Get("PATH"),
		Getenv:   hostenv.Get,
		// Skills agents read (ADR-0043): yours, other tools' and the
		// built-ins written out for them.
		ReadOnly: nonEmpty(library.UserSkillsDir, library.AgentsSkillsDir, library.BuiltinSkillsDir),
	}
}

// wireTeamDraft gives the setup's team step its "describe it" flow
// (F-190). It resolves env.Root at call time: the wizard may have just
// created the workspace, so the sandbox comes from a fresh audit of it.
func wireTeamDraft(env *wizard.Env, userCfg string, cliLook func(string) (string, error)) {
	load := func() (*workspace.Workspace, *agentkitOrg.Org, error) {
		w, err := workspace.Load(env.Root)
		if err != nil {
			return nil, nil, err
		}
		o, err := agentkitOrg.Load(env.Root)
		return w, o, err
	}
	options := func(w *workspace.Workspace, o *agentkitOrg.Org) teamgen.Options {
		opt := composeOptions(w, o)
		return teamgen.Options{AgentTaken: opt.AgentTaken, TeamTaken: opt.TeamTaken, Voices: opt.Voices, Integrations: integrationChoices(w.Root)}
	}
	env.Library = func() *library.Store {
		w, err := workspace.Load(env.Root)
		if err != nil {
			return nil
		}
		return library.Open(w)
	}
	env.DraftTeam = func(ctx context.Context, engine string, req teamgen.Request) (teamgen.Draft, error) {
		w, o, err := load()
		if err != nil {
			return teamgen.Draft{}, err
		}
		decision := boot.Audit(bootInput(w.Root, userCfg))
		if decision.Block != "" {
			return teamgen.Draft{}, errors.New(decision.Block)
		}
		if decision.Sandbox == nil {
			return teamgen.Draft{}, fmt.Errorf("no sandbox for %s, so nothing was started", w.Root)
		}
		b := openBus(w)
		if b == nil {
			return teamgen.Draft{}, fmt.Errorf("the workspace's message log could not be opened")
		}
		lib := library.Open(w)
		req.Project, req.Integrations = projectFacts(w), integrationChoices(w.Root)
		reply, err := agentkitRuntime.AskEngine(ctx, agentkitRuntime.Config{
			WS: w, Bus: b, Approvals: tools.NewApprovals(),
			Sandbox: guardWorkspace(decision.Sandbox, w, decision.Worktrees.Base()),
			CLIs:    clirun.NewRegistry(cliLook), CLIEnv: hostenv.Env(), CLIEnvFunc: hostenv.Env,
			Redact: secretRedactor.Func(), PushGuard: pushGuard(w), Spend: budget.Open(w.Root),
		}, engine, teamgen.Prompt(req, lib))
		if err != nil {
			return teamgen.Draft{}, err
		}
		return teamgen.Parse(reply, lib, options(w, o))
	}
	env.CleanTeam = func(d teamgen.Draft) (teamgen.Draft, error) {
		w, o, err := load()
		if err != nil {
			return teamgen.Draft{}, err
		}
		return teamgen.Clean(d, library.Open(w), options(w, o))
	}
	env.HireTeam = func(d teamgen.Draft) ([]starter.Result, error) {
		w, o, err := load()
		if err != nil {
			return nil, err
		}
		lib := library.Open(w)
		// The roster can change while a draft waits for its review.
		if d, err = teamgen.Clean(d, lib, options(w, o)); err != nil {
			return nil, err
		}
		return starter.ApplyAll(w, o, lib, []starter.Template{d.Template()})
	}
}

// integrationChoices is the official list a draft may propose from (F-209).
func integrationChoices(root string) []teamgen.Choice {
	var out []teamgen.Choice
	for _, r := range integrationRows(root) {
		out = append(out, teamgen.Choice{Plugin: r.Plugin, Name: r.Name, Description: r.Description, Installed: r.Installed})
	}
	return out
}

// projectFacts is what the repositories say about themselves: the saved
// brief, else one detected from the repos, and the member names.
func projectFacts(w *workspace.Workspace) string {
	b, ok, err := brief.Load(w.Root)
	if err != nil || !ok {
		b = brief.Detect(w.Root, memberDirs(w))
	}
	var names []string
	for _, m := range w.Members() {
		names = append(names, m.Name+" ("+filepath.Base(m.Path)+")")
	}
	return strings.TrimSpace("Repositories: " + strings.Join(names, ", ") + "\n" + b.Render())
}
