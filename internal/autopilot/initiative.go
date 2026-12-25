package autopilot

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
)

// Turns starts ordinary agent turns.
type Turns interface {
	Handle(ctx context.Context, msg bus.Message)
}

// ReadOnlyTurns starts turns that cannot write (F-144). tests runs the
// members' tests first and hands the agent the result.
type ReadOnlyTurns interface {
	InitiativeTurn(ctx context.Context, agent string, trigger bus.Message, mode, request string, tests bool) error
}

// CanStart refuses a read-only card on a runtime without read-only turns:
// it must never fall back to a turn that writes (ADR-0011).
func (c Card) CanStart(rt Turns) error {
	if c.Mode == "" {
		return nil
	}
	if _, ok := rt.(ReadOnlyTurns); !ok {
		return fmt.Errorf("autopilot %q: it is read-only and this runtime has no read-only turns", c.Slug)
	}
	return nil
}

// Start runs the card's turn for its posted prompt; it blocks until the
// turn is over. A read-only turn posts its own failures in the thread.
func (c Card) Start(ctx context.Context, rt Turns, posted bus.Message) {
	if c.Mode == "" {
		rt.Handle(ctx, posted)
		return
	}
	if ro, ok := rt.(ReadOnlyTurns); ok {
		_ = ro.InitiativeTurn(ctx, c.Agent, posted, c.Mode, c.Prompt, c.Tests)
	}
}

// Member is an agent and its role, as initiative hands out its chores.
type Member struct{ ID, Role string }

// initiativePrefix marks the cards initiative owns.
const initiativePrefix = "own-"

// chores are what a team does without being asked (F-210): three short
// read-only runs a day. None can change a file, install or push.
var chores = []struct {
	slug, name, schedule, mode, prompt string
	tests                              bool
	roles                              []string // who does it, best first
}{
	{"own-check", "Test check", "daily 09:30", "ask",
		"Nobody asked for this: it is your daily check. The test results are below. If something fails, say which test, the " +
			"likely cause and where to look. If it all passes, say so in one line. If the tests could not run, say what is missing.",
		true, []string{"tester", "reviewer", "fixer"}},
	{"own-plan", "Next step", "daily 10:00", "plan",
		"Nobody asked for this: it is your daily suggestion. Look at the board and the code, pick the one thing most worth " +
			"doing next (an open card first, else a small improvement you can point at in the code) and publish a short plan " +
			"for it. The human approves or rejects it; nothing happens before that.",
		false, []string{"lead", "planner", "product-manager", "fullstack", "backend", "frontend"}},
	{"own-review", "Second look", "daily 14:00", "review",
		"Nobody asked for this: it is your daily second look. Review the commits of the last day in each repository. Report " +
			"only real problems, worst first, with file and line. If there are none or no new commits, say so in one line.",
		false, []string{"reviewer", "tester", "fixer"}},
}

// Initiative reports whether the team works on its own.
func (s *Store) Initiative() bool {
	return slices.ContainsFunc(s.List(), func(c Card) bool {
		return c.Enabled && c.Mode != "" && strings.HasPrefix(c.Slug, initiativePrefix)
	})
}

// SetInitiative turns the team's own chores on, handed to the members
// whose role fits, or pauses them.
func (s *Store) SetInitiative(on bool, team []Member) error {
	if on && len(team) == 0 {
		return fmt.Errorf("autopilot: there is nobody on the team yet")
	}
	for _, ch := range chores {
		have, exists := s.Get(ch.slug)
		if exists && have.Mode == "" {
			return fmt.Errorf("autopilot: %q is a card of yours; rename it first", ch.slug)
		}
		if !on {
			if exists && have.Enabled {
				if err := s.SetEnabled(ch.slug, false); err != nil {
					return err
				}
			}
			continue
		}
		sch, err := ParseSchedule(ch.schedule)
		if err != nil {
			return err
		}
		who := pick(team, ch.roles)
		if exists {
			err = s.mutate(ch.slug, func(c *Card) { c.Agent, c.Enabled = who, true })
		} else {
			err = s.add(Card{Slug: ch.slug, Name: ch.name, Agent: who, Prompt: ch.prompt,
				Schedule: sch, Enabled: true, Mode: ch.mode, Tests: ch.tests})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// pick is the first member with the best fitting role, else the first.
func pick(team []Member, roles []string) string {
	for _, r := range roles {
		for _, m := range team {
			if m.Role == r {
				return m.ID
			}
		}
	}
	return team[0].ID
}
