// Package teamgen turns a description of what someone is building into a
// team (F-190). It writes the prompt and reads the reply; who runs the
// model is the caller's business. The model only picks from the behaviour
// library: what an agent may do still comes from its role.
package teamgen

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/drjzlyan/dhi/internal/agentkit/library"
	"github.com/drjzlyan/dhi/internal/agentkit/org"
	"github.com/drjzlyan/dhi/internal/agentkit/starter"
	"github.com/drjzlyan/dhi/internal/agentkit/untrusted"
)

const (
	// MaxMembers caps one draft: a bigger crew waits on you more than it works.
	MaxMembers = 8
	// MaxFocus is the longest focus kept, so a review can show all of it.
	MaxFocus   = 240
	maxWhy     = 140
	maxName    = 14
	maxProject = 6000
)

// Member is one proposed agent.
type Member struct {
	Name    string   `json:"name"`
	Role    string   `json:"role"`
	Persona string   `json:"persona"`
	Skills  []string `json:"skills"`
	Focus   string   `json:"focus"` // its job on this project, in its instructions
	Why     string   `json:"why"`   // shown in the review only
}

// Draft is a proposed team. Lead is a member's name, or "" for you.
type Draft struct {
	Team    string   `json:"team"`
	Lead    string   `json:"lead"`
	Summary string   `json:"summary"`
	Members []Member `json:"members"`
	// Integrations are the tools the team would work in (F-209). A proposal
	// only: setup installs one when the user adds it.
	Integrations []Integration `json:"integrations,omitempty"`
	// Notes say what DHI changed in the reply (an unknown role, a taken name).
	Notes []string `json:"-"`
}

// Integration is one proposed plugin from the official list.
type Integration struct {
	Name   string `json:"-"` // the display name, from the list
	Plugin string `json:"plugin"`
	Why    string `json:"why"`
}

// Choice is an official integration a draft may propose.
type Choice struct {
	Plugin, Name, Description string
	Installed                 bool // there already: not proposed again
}

// Request is what a draft is made from. Prev and Change revise a draft.
type Request struct {
	Description  string
	Project      string // the brief and stack, repo text
	Integrations []Choice
	Prev         *Draft
	Change       string
}

// Prompt asks for one JSON object describing the team.
func Prompt(req Request, lib *library.Store) string {
	var b strings.Builder
	b.WriteString("You staff a software team of AI agents for one person. Pick the smallest team that covers what they are building.\n\n")
	b.WriteString("What they are building, in their words:\n" + strings.TrimSpace(req.Description) + "\n\n")
	if p := strings.TrimSpace(req.Project); p != "" {
		if r := []rune(p); len(r) > maxProject {
			p = string(r[:maxProject])
		}
		b.WriteString("What their repository says. " + untrusted.Rule + "\n" + untrusted.Wrap("project", p) + "\n\n")
	}
	var cards strings.Builder
	list := func(title string, es []library.Entry) {
		cards.WriteString(title + ":\n")
		for _, e := range es {
			cards.WriteString("- " + e.Slug + ": " + oneLine(e.Description, 160) + "\n")
		}
	}
	list("Roles (use only these)", lib.Roles())
	list("Personas (use only these)", lib.Personas())
	list("Skills (use only these, or none)", lib.Skills())
	// Fenced: an installed skill's description is a third party's text.
	b.WriteString("The library to pick from:\n" + untrusted.Wrap("library", cards.String()) + "\n\n")
	ask := ""
	var offer []string
	for _, c := range req.Integrations {
		if !c.Installed {
			offer = append(offer, "- "+c.Plugin+": "+c.Name+". "+oneLine(c.Description, 160))
		}
	}
	if len(offer) > 0 {
		b.WriteString("Integrations the team can work in (use only these, or none):\n" + strings.Join(offer, "\n") + "\n\n")
		ask = `,"integrations":[{"plugin":"integration slug","why":"what the team does with it, in a few words"}]`
	}
	if req.Prev != nil {
		prev, _ := json.Marshal(req.Prev)
		b.WriteString("You already proposed this team:\n" + string(prev) + "\n\nThey asked for this change. Keep everything it does not touch:\n" + strings.TrimSpace(req.Change) + "\n\n")
	}
	fmt.Fprintf(&b, `Reply with ONLY one JSON object, no code fence:
{"team":"short-slug","lead":"name of a member, or empty if the person leads","summary":"one sentence: why this team","members":[{"name":"one short first name","role":"role slug","persona":"persona slug","skills":["skill slug"],"focus":"what this agent owns on THIS project, naming its areas and standards; at most %d characters","why":"why the team needs it, in a few words"}]%s}

Rules: 2 to %d members. Add a lead only for 3 or more members. Exactly one role each. No two members with the same focus or the same persona: pick voices that suit the person's words and would be good company together. Always cover checking the work (tester or reviewer). Propose an integration only when their words or repository name that product. Do not use tools.`, MaxFocus, ask, MaxMembers)
	return b.String()
}

// Options says what is taken in the workspace.
type Options struct {
	AgentTaken func(id string) bool // existing and archived agents
	TeamTaken  func(slug string) bool
	Voices     []string // personas of the agents already here
	// Integrations a draft may propose; anything else is left out.
	Integrations []Choice
}

// Parse reads the reply and makes it valid: everything it had to change is
// in Notes. It fails only when no usable member is left.
func Parse(reply string, lib *library.Store, opt Options) (Draft, error) {
	i, j := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if i < 0 || j <= i {
		return Draft{}, fmt.Errorf("the reply was not a team: %q", oneLine(reply, 120))
	}
	var d Draft
	if err := json.Unmarshal([]byte(reply[i:j+1]), &d); err != nil {
		return Draft{}, fmt.Errorf("the reply was not a team DHI can read: %v", err)
	}
	return Clean(d, lib, opt)
}

// Clean validates a draft, from a reply or from the review's edits.
func Clean(d Draft, lib *library.Store, opt Options) (Draft, error) {
	out := Draft{Summary: oneLine(d.Summary, 200)}
	note := func(f string, a ...any) { out.Notes = append(out.Notes, fmt.Sprintf(f, a...)) }
	used := map[string]bool{org.Human: true, "dhi": true, "human": true}
	taken := func(id string) bool { return used[id] || (opt.AgentTaken != nil && opt.AgentTaken(id)) }
	voices := starter.Voices{}
	for _, p := range opt.Voices {
		voices.Take(p)
	}
	for _, m := range d.Members {
		if p := strings.ToLower(strings.TrimSpace(m.Persona)); p != "" {
			voices.Take(p)
		}
	}
	lead := ""
	for _, m := range d.Members {
		if len(out.Members) == MaxMembers {
			note("kept the first %d members", MaxMembers)
			break
		}
		asked := oneLine(m.Name, 40)
		m.Role = strings.ToLower(strings.TrimSpace(m.Role))
		if _, ok := lib.Role(m.Role); !ok {
			note("left out %s: there is no role %q", orWord(asked, "a member"), oneLine(m.Role, 30))
			continue
		}
		name, id := cleanName(m.Name)
		if id == "" || taken(id) {
			name, id = starter.FreeName(taken)
			if asked != "" {
				note("%s is called %s: the name was taken or not usable", asked, name)
			}
		}
		used[id] = true
		if d.Lead != "" && strings.EqualFold(strings.TrimSpace(d.Lead), strings.TrimSpace(m.Name)) {
			lead = name
		}
		m.Name = name
		m.Persona = strings.ToLower(strings.TrimSpace(m.Persona))
		if _, ok := lib.Persona(m.Persona); !ok {
			m.Persona = voices.For(m.Role)
		}
		var skills []string
		seen := map[string]bool{}
		for _, s := range m.Skills {
			s = strings.TrimSpace(s)
			if _, ok := lib.Skill(s); !ok {
				note("%s: there is no skill %q here", name, oneLine(s, 30))
				continue
			}
			if !seen[s] {
				seen[s] = true
				skills = append(skills, s)
			}
		}
		m.Skills = skills
		m.Focus, m.Why = oneLine(m.Focus, MaxFocus), oneLine(m.Why, maxWhy)
		out.Members = append(out.Members, m)
	}
	if len(out.Members) == 0 {
		return Draft{}, fmt.Errorf("the reply had no member with a role this workspace knows")
	}
	out.Lead = lead
	out.Integrations = cleanIntegrations(d.Integrations, opt.Integrations, note)
	base := slug(d.Team)
	if base == "" {
		base = "team"
	}
	out.Team = base
	for n := 2; opt.TeamTaken != nil && opt.TeamTaken(out.Team); n++ {
		out.Team = fmt.Sprintf("%s-%d", base, n)
	}
	return out, nil
}

func cleanIntegrations(in []Integration, known []Choice, note func(string, ...any)) []Integration {
	var out []Integration
	seen := map[string]bool{}
	for _, x := range in {
		x.Plugin = strings.ToLower(oneLine(x.Plugin, 40))
		if seen[x.Plugin] {
			continue
		}
		seen[x.Plugin] = true
		i := slices.IndexFunc(known, func(c Choice) bool { return c.Plugin == x.Plugin })
		if i < 0 {
			note("left out %q: it is not one of the official integrations", x.Plugin)
			continue
		}
		if known[i].Installed {
			continue
		}
		x.Name, x.Why = known[i].Name, oneLine(x.Why, maxWhy)
		out = append(out, x)
	}
	return out
}

// Drop removes member i. A dropped lead is replaced by another member who
// plans, or by you.
func (d Draft) Drop(i int) Draft {
	if i < 0 || i >= len(d.Members) {
		return d
	}
	gone := d.Members[i].Name
	d.Members = append(append([]Member(nil), d.Members[:i]...), d.Members[i+1:]...)
	if d.Lead == gone {
		d.Lead = ""
		for _, m := range d.Members {
			if m.Role == "lead" || m.Role == "planner" || m.Role == "product-manager" {
				d.Lead = m.Name
				break
			}
		}
	}
	return d
}

// Template is the draft as starter.ApplyAll writes it.
func (d Draft) Template() starter.Template {
	t := starter.Template{Slug: "described", Name: d.Team, Description: d.Summary, Team: d.Team, Lead: org.Human}
	for _, m := range d.Members {
		_, id := cleanName(m.Name)
		if m.Name == d.Lead {
			t.Lead = id
		}
		t.Employees = append(t.Employees, starter.Employee{
			ID: id, Name: m.Name, Role: m.Role, Persona: m.Persona, Skills: m.Skills, Focus: m.Focus,
		})
	}
	return t
}

// cleanName keeps a plain first name and the agent id it gives.
func cleanName(s string) (name, id string) {
	s = strings.TrimSpace(s)
	if f := strings.Fields(s); len(f) > 0 {
		s = f[0]
	}
	var b strings.Builder
	for _, r := range s {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || (b.Len() > 0 && unicode.IsDigit(r))) {
			b.WriteRune(r)
		}
		if b.Len() == maxName {
			break
		}
	}
	id = strings.ToLower(b.String())
	if len(id) < 2 {
		return "", ""
	}
	return strings.ToUpper(id[:1]) + b.String()[1:], id
}

func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
		if b.Len() >= 24 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// oneLine drops control and format characters (an escape sequence must not reach the
// terminal, nor a reversed line the review) and keeps at most n runes.
func oneLine(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}

func orWord(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}
