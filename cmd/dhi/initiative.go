package main

import (
	"slices"

	agentkitOrg "github.com/drjzlyan/dhi/internal/agentkit/org"
	"github.com/drjzlyan/dhi/internal/autopilot"
	"github.com/drjzlyan/dhi/internal/tui/surfaces/wizard"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// wireInitiative gives setup its initiative step (F-210). It resolves
// env.Root at call time: the wizard may have just created the workspace.
func wireInitiative(env *wizard.Env) {
	open := func() (*workspace.Workspace, *autopilot.Store, error) {
		w, err := workspace.Load(env.Root)
		if err != nil {
			return nil, nil, err
		}
		s, err := autopilot.Open(w)
		return w, s, err
	}
	env.Initiative = func() bool {
		_, s, err := open()
		return err == nil && s.Initiative()
	}
	env.SetInitiative = func(on bool) error {
		w, s, err := open()
		if err != nil {
			return err
		}
		o, err := agentkitOrg.Load(w.Root)
		if err != nil {
			return err
		}
		roster, err := agentkitOrg.LoadRoster(w)
		if err != nil {
			return err
		}
		gone := o.Archived(w)
		var team []autopilot.Member
		for _, a := range roster {
			if !slices.Contains(gone, a.ID) {
				team = append(team, autopilot.Member{ID: a.ID, Role: a.Role})
			}
		}
		return s.SetInitiative(on, team)
	}
}
