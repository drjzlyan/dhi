package runtime

import (
	"fmt"
	"sort"
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/behavior"
	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/library"
	"github.com/drjzlyan/dhi/internal/agentkit/manifest"
	"github.com/drjzlyan/dhi/internal/agentkit/org"
	"github.com/drjzlyan/dhi/internal/agentkit/profile"
	"github.com/drjzlyan/dhi/internal/agentkit/untrusted"
)

// self is who m is and who it works with (F-212): its first team when it
// is on one, else everyone in the office.
func (r *Runtime) self(m *manifest.Agent) behavior.Self {
	r.mu.Lock()
	by := make(map[string]behavior.Mate, len(r.agents))
	for id, e := range r.agents {
		by[id] = mate(e.m)
	}
	r.mu.Unlock()
	s := behavior.Self{Mate: mate(m)}
	ids := make([]string, 0, len(by))
	for id := range by {
		ids = append(ids, id)
	}
	if r.cfg.Org != nil {
		if on := r.cfg.Org.TeamsOf(m.ID); len(on) > 0 {
			if t, ok := r.cfg.Org.Team(on[0]); ok {
				s.Team, ids = t.Name, append([]string(nil), t.Members...)
				switch {
				case t.Lead == m.ID:
					s.Lead = "you"
				case t.Lead != "" && t.Lead != org.Human:
					s.Lead = t.Lead
					if l, ok := by[t.Lead]; ok {
						s.Lead = l.Name
					}
				}
			}
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if o, ok := by[id]; ok && id != m.ID {
			s.Mates = append(s.Mates, o)
		}
	}
	return s
}

func mate(m *manifest.Agent) behavior.Mate {
	name := m.Name
	if name == "" {
		name = m.ID
	}
	return behavior.Mate{ID: m.ID, Name: name, Role: m.Role}
}

// humourBlock lets the agent be funny in a chat with a person (F-212).
// Reviews, plans and turns another agent or DHI started stay plain: other
// agents and DHI act on those words.
func (r *Runtime) humourBlock(m *manifest.Agent, p *library.Persona, trigger bus.Message, mode string) string {
	if p == nil || trigger.Author != bus.Human || m.Role == "reviewer" || mode == behavior.ModePlan || mode == behavior.ModeReview {
		return ""
	}
	if rule := r.tuning().Principal.HumourRule(p.Humour); rule != "" {
		return "\n\n" + rule
	}
	return ""
}

// recordBlock is the agent's track record, from the cards DHI keeps.
func (r *Runtime) recordBlock(agentID string) string {
	if r.cfg.Tasks == nil {
		return ""
	}
	t := profile.TrackOf(r.cfg.Tasks.List(), agentID)
	if t.Cards == 0 {
		return ""
	}
	var b, d strings.Builder
	b.WriteString("\n\nYour record here, as DHI wrote it down: " + t.Line() + ".")
	for _, c := range t.Recent {
		d.WriteString("- finished: " + truncateRunes(c.Title, 100) + "\n")
	}
	if t.StumbleCard != "" {
		fmt.Fprintf(&d, "- last run that did not end well, %s, on %s: %s\n", t.Stumble.Finished.Format("2006-01-02"),
			truncateRunes(t.StumbleCard, 100), truncateRunes(t.Stumble.Error, 160))
	}
	if d.Len() > 0 {
		b.WriteString("\n" + untrusted.Wrap("record", d.String()))
	}
	return b.String()
}
