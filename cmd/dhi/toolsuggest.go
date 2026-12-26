package main

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/agentkit/install"
	"github.com/drjzlyan/dhi/internal/agentkit/setprop"
	"github.com/drjzlyan/dhi/internal/hosttools"
)

// toolSuggest records an agent's wish for a tool (F-217): a program DHI
// knows the package-manager command of, or the integration of a company DHI
// has checked. Nothing is installed here; the human says yes in Settings →
// PROPOSALS, where the exact command is shown first (ADR-0044).
func toolSuggest(root string, market func(context.Context) (*install.Marketplace, error)) func(ctx context.Context, agent, name, reason string) (string, error) {
	return func(ctx context.Context, agent, name, reason string) (string, error) {
		p, err := suggestedTool(ctx, root, name, market)
		if err != nil {
			return "", err
		}
		store := setprop.Open(root)
		if no, err := store.Declined(p.Key); err != nil {
			return "", err
		} else if no {
			return "", fmt.Errorf("the human already said no to %s; carry on without it and do not ask again", name)
		}
		p.Agent, p.Rationale, p.Layer = agent, reason, setprop.LayerInstall
		_, err = store.Propose(p)
		return p.Value, err
	}
}

// suggestedTool resolves name to the proposal it would become.
func suggestedTool(ctx context.Context, root, name string, market func(context.Context) (*install.Marketplace, error)) (setprop.Proposal, error) {
	var none setprop.Proposal
	want := strings.ToLower(strings.TrimSpace(name))
	if t, ok := hosttools.Get(want); ok && t.ForThisOS(runtime.GOOS) {
		if p, found := hosttools.Find(t); found {
			return none, fmt.Errorf("%s is already installed: %s", t.Name, p)
		}
		in, ok := hosttools.Recipe(t)
		if !ok {
			return none, fmt.Errorf("DHI has no install command for %s on this machine; tell the human it would help and that %s says how to get it", t.Name, t.Doc)
		}
		return setprop.Proposal{Key: setprop.ToolPrefix + t.Name, Value: in.String()}, nil
	}
	m, err := market(ctx)
	if err != nil {
		return none, fmt.Errorf("%q is not a program DHI can install, and the integrations could not be listed: %w", name, err)
	}
	have := installedPlugins(root)
	var companies []string
	for _, e := range m.Search("") {
		v, ok := install.VendorOf(e.Source)
		if !ok {
			continue
		}
		if want != strings.ToLower(v.Company) && want != strings.ToLower(e.Name) {
			companies = append(companies, v.Company)
			continue
		}
		if have[e.Name] {
			return none, fmt.Errorf("the %s integration is already added; ask the human to give it to you (Settings → INTEGRATIONS → g)", v.Company)
		}
		return setprop.Proposal{Key: setprop.IntegrationPrefix + e.Name, Value: v.Company + "'s own integration, on " + strings.Join(v.Hosts, ", ")}, nil
	}
	var tools []string
	for _, t := range hosttools.Tools {
		if _, found := hosttools.Find(t); !found && t.ForThisOS(runtime.GOOS) {
			if _, ok := hosttools.Recipe(t); ok {
				tools = append(tools, t.Name)
			}
		}
	}
	slices.Sort(companies)
	return none, fmt.Errorf("DHI does not install %q. Programs it can install here: %s. Integrations: %s. Anything else: tell the human in your reply why it would help",
		name, strings.Join(tools, ", "), strings.Join(slices.Compact(companies), ", "))
}

// installedPlugins are the plugins whose servers are already added.
func installedPlugins(root string) map[string]bool {
	have := map[string]bool{}
	for _, sc := range []install.Scope{workspaceScope(root), userScope()} {
		if l, err := install.ReadLock(sc.LockPath); err == nil {
			for _, r := range l.Servers {
				have[r.Plugin] = true
			}
		}
	}
	return have
}

// installFromSettings runs an approved install in the user's terminal and
// reports whether the tool is there afterwards.
func installFromSettings(name string, done func(error)) {
	cmd := runInstall(name, func(err error) tea.Msg {
		if t, ok := hosttools.Get(name); err == nil && ok {
			if _, found := hosttools.Find(t); !found {
				err = fmt.Errorf("the command finished, but %s is still not found", name)
			}
		}
		done(err)
		return nil
	})
	// Not on the UI loop: Send would wait for the loop that is calling us.
	go func() { uiSend(cmd()) }()
}
