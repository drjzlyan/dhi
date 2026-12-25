package wizard

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/agentkit/library"
	"github.com/drjzlyan/dhi/internal/agentkit/teamgen"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// describe is the team toggle's "say what you are building" choice (F-190).
const describe = "describe it"

// draftView is the describe flow inside the team step: write, wait,
// review. Nothing is written until the review is accepted.
type draftView struct {
	env    *Env
	engine func() string // the engine row's choice ("claude"), "" = none
	// detecting: the CLIs are still being looked up; waiting holds the
	// request until they are known.
	detecting func() bool
	installed func() bool
	waiting   *teamgen.Request

	open  bool // the flow owns the step's keys
	in    kit.Input
	desc  string
	draft *teamgen.Draft
	cur   int

	change   *kit.Input // asking for a change in words
	edit     *kit.Form  // editing the selected member
	personas []string
	samples  map[string]string // persona → its sample line, read once
	roles    []string

	running bool
	gen     int // drops the reply of a cancelled or older draft
	cancel  context.CancelFunc
	started time.Time
	err     string
	noTools bool // the user took the proposed integrations out
	rows    int  // rows there are to draw in; 0 = unknown
	queued  tea.Cmd
}

type draftMsg struct {
	gen   int
	draft teamgen.Draft
	err   error
}

func (v *draftView) start(req teamgen.Request) {
	v.waiting = nil
	if v.detecting() {
		v.running, v.started, v.err, v.waiting = true, v.env.now(), "", &req
		return
	}
	eng := v.engine()
	if eng == "" {
		v.running = false
		v.err = "drafting needs a coding CLI: install one, or press esc and pick a ready-made team"
		if v.installed() {
			v.err = "drafting needs an engine: press esc and pick one on the engine row"
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.gen++
	v.running, v.cancel, v.started, v.err = true, cancel, v.env.now(), ""
	gen, run := v.gen, v.env.DraftTeam
	v.queued = func() tea.Msg {
		defer cancel()
		d, err := run(ctx, "cli:"+eng, req)
		return draftMsg{gen: gen, draft: d, err: err}
	}
}

func (v *draftView) stop() {
	if v.cancel != nil {
		v.cancel()
	}
	v.gen++
	v.running, v.waiting = false, nil
}

func (v *draftView) update(m draftMsg) {
	if m.gen != v.gen || !v.running {
		return
	}
	v.running = false
	if m.err != nil {
		v.err = m.err.Error()
		return
	}
	v.draft, v.cur, v.change, v.noTools = &m.draft, 0, nil, false
}

// key handles one key; done reports the draft was accepted.
func (v *draftView) key(key string) (done bool) {
	switch {
	case v.running:
		if key == "esc" {
			v.stop()
		}
	case v.edit != nil:
		v.editKey(key)
	case v.change != nil:
		switch key {
		case "esc":
			v.change = nil
		case "enter":
			if c := strings.TrimSpace(v.change.Value); c != "" {
				v.start(teamgen.Request{Description: v.desc, Prev: v.draft, Change: c})
			}
		default:
			v.change.HandleKey(key)
		}
	case v.draft != nil:
		return v.reviewKey(key)
	default:
		switch key {
		case "esc":
			v.open, v.err = false, ""
		case "enter":
			if v.desc = strings.TrimSpace(v.in.Value); v.desc == "" {
				v.err = "say what you are building first"
				return false
			}
			v.start(teamgen.Request{Description: v.desc})
		default:
			v.err = ""
			v.in.HandleKey(key)
		}
	}
	return false
}

func (v *draftView) reviewKey(key string) bool {
	d := v.draft
	switch key {
	case "j", "down":
		v.cur = min(v.cur+1, len(d.Members)-1)
	case "k", "up":
		v.cur = max(v.cur-1, 0)
	case "x", "delete":
		if len(d.Members) == 1 {
			v.err = "a team needs someone: press c to ask for a different one"
			return false
		}
		next := d.Drop(v.cur)
		v.draft, v.cur, v.err = &next, min(v.cur, len(next.Members)-1), ""
	case "t":
		v.noTools = !v.noTools && len(d.Integrations) > 0
	case "c":
		in := kit.NewInput("", "e.g. add someone for security, one fewer frontend")
		v.change, v.err = &in, ""
	case "e":
		v.openEdit()
	case "esc":
		v.draft, v.err = nil, "" // back to the words, which are kept
	case "enter":
		return true
	}
	return false
}

func (v *draftView) openEdit() {
	m := v.draft.Members[v.cur]
	lib := v.env.Library()
	if lib == nil {
		v.err = "the behaviour library is not available"
		return
	}
	v.roles, v.personas = slugs(lib.Roles()), slugs(lib.Personas())
	at := func(list []string, s string) int {
		for i, x := range list {
			if x == s {
				return i
			}
		}
		return 0
	}
	v.edit = kit.NewForm("", kit.NewTextField("name", m.Name),
		kit.NewToggleField("role", v.roles, at(v.roles, m.Role)),
		kit.NewToggleField("voice", v.personas, at(v.personas, m.Persona)),
		kit.NewTextField("focus", m.Focus))
	v.err = ""
}

func slugs(es []library.Entry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Slug
	}
	return out
}

func (v *draftView) editKey(key string) {
	switch v.edit.HandleKey(key) {
	case kit.FormCancel:
		v.edit = nil
	case kit.FormSubmit:
		val := v.edit.Values()
		d := *v.draft
		d.Members = append([]teamgen.Member(nil), d.Members...)
		m := &d.Members[v.cur]
		if d.Lead == m.Name {
			d.Lead = val[0]
		}
		m.Name, m.Role, m.Persona, m.Focus = val[0], val[1], val[2], val[3]
		clean, err := v.env.CleanTeam(d)
		if err != nil {
			v.edit.SetError(err.Error())
			return
		}
		v.draft, v.edit = &clean, nil
	}
}

// keys is the whole legend while the flow is open.
func (v *draftView) keys() []string {
	switch {
	case v.running:
		return []string{"esc cancel"}
	case v.edit != nil:
		return []string{"enter save", "tab next field", "esc cancel"}
	case v.change != nil:
		return []string{"enter redraft", "esc cancel"}
	case v.draft != nil:
		keys := []string{"enter hire them", "c change it", "e edit", "x drop"}
		if len(v.draft.Integrations) > 0 {
			keys = append(keys, "t tools on/off")
		}
		return append(keys, "j/k select", "esc start over")
	}
	return []string{"enter draft a team", "esc other ways"}
}

func (v *draftView) view(w, f int) []string {
	head := func(s string) string { return theme.TextStyle().Bold(true).Render(s) }
	var out []string
	wrap := func(s string, st func(...string) string) {
		for _, l := range kit.WrapWords(s, w) {
			out = append(out, st(l))
		}
	}
	switch {
	case v.edit != nil:
		out = append(out, head("Edit "+v.draft.Members[v.cur].Name), "")
		return append(out, v.edit.ViewWidth(w)...)
	case v.running:
		what := "Putting your team together…"
		if v.draft != nil {
			what = "Reworking your team…"
		}
		out = append(out, head(what), "")
		wrap("“"+v.desc+"”", theme.TextDim().Render)
		wait := kit.SpinnerGlyph(f) + " " + v.engine() + " is reading your project and picking roles"
		if v.waiting != nil {
			wait = kit.SpinnerGlyph(f) + " finding your coding CLI"
		}
		if s := int(v.env.now().Sub(v.started) / time.Second); s > 0 {
			wait += fmt.Sprintf(" · %ds", s)
		}
		return append(out, "", theme.InfoText().Render(wait))
	case v.draft != nil:
		if out = v.review(w, false); v.rows > 0 && len(out) > v.rows {
			out = v.review(w, true)
		}
	default:
		out = append(out, head("What are you building?"))
		wrap("Say it the way you would to a new hire. DHI drafts the team; you decide who stays.", theme.TextDim().Render)
		out = append(out, "")
		out = append(out, v.in.View(w)...)
	}
	if v.err != "" {
		out = append(out, "")
		wrap(theme.GlyphCross+" "+v.err, theme.DangerText().Render)
	}
	return out
}

// tools are the proposed integrations. The next step adds them, with your
// yes; nothing here installs.
func (v *draftView) tools(w int) []string {
	if len(v.draft.Integrations) == 0 {
		return nil
	}
	if v.noTools {
		return []string{"", theme.TextMuted().Render("  no tools suggested in the next step (t brings them back)")}
	}
	out := []string{"", theme.TextStyle().Render("  Tools they could work in") + theme.TextMuted().Render("  you add them next")}
	for _, x := range v.draft.Integrations {
		line := "    " + theme.AccentText().Render(x.Name)
		if x.Why != "" {
			line += theme.TextDim().Render("  " + x.Why)
		}
		out = append(out, kit.ClipEllipsis(line, w))
	}
	return out
}

// sample is how a persona talks, in quotes; "" when its card has none.
func (v *draftView) sample(persona string) string {
	if v.samples == nil && v.env.Library != nil {
		v.samples = map[string]string{}
		if lib := v.env.Library(); lib != nil {
			for _, e := range lib.Personas() {
				if p, ok := lib.Persona(e.Slug); ok && p.Sample != "" {
					v.samples[e.Slug] = "“" + p.Sample + "”"
				}
			}
		}
	}
	return v.samples[persona]
}

// review lists the team. folded shows the focus of the selected agent
// only, for a terminal too short for all of them.
func (v *draftView) review(w int, folded bool) []string {
	d := v.draft
	out := []string{theme.TextStyle().Bold(true).Render("Meet "+d.Team) +
		theme.TextMuted().Render("  "+kit.Count(len(d.Members), "agent"))}
	for _, l := range kit.WrapWords(d.Summary, w) {
		out = append(out, theme.TextDim().Render(l))
	}
	out = append(out, "")
	for i, m := range d.Members {
		mark, name := "  ", theme.TextStyle()
		if i == v.cur {
			mark, name = theme.TabActive().Render(theme.GlyphCursor)+" ", theme.TabActive()
		}
		line := mark + name.Render(fmt.Sprintf("%-10s", m.Name)) + theme.AccentText().Render(m.Role) + theme.TextMuted().Render(" · "+m.Persona)
		if len(m.Skills) > 0 {
			line += theme.TextMuted().Render(" · " + strings.Join(m.Skills, ", "))
		}
		if m.Name == d.Lead {
			line += theme.WarningText().Render("  " + theme.GlyphDiamond + " leads the team")
		}
		rows := []string{line}
		// The focus becomes the agent's instructions, so all of it shows.
		focus := kit.WrapWords(m.Focus, max(w-4, 20))
		if folded && i != v.cur {
			focus = nil
		}
		for _, l := range focus {
			rows = append(rows, "    "+theme.TextDim().Render(l))
		}
		if i == v.cur {
			for _, l := range kit.WrapWords(v.sample(m.Persona), max(w-4, 20)) {
				if l != "" {
					rows = append(rows, "    "+theme.AccentText().Render(l))
				}
			}
		}
		if i == v.cur && m.Why != "" {
			for _, l := range kit.WrapWords("why: "+m.Why, max(w-4, 20)) {
				rows = append(rows, "    "+theme.TextMuted().Render(l))
			}
		}
		for _, r := range rows {
			r = kit.ClipEllipsis(r, w)
			if i == v.cur {
				r = kit.PaintRow(r, w, theme.SelectionBg())
			}
			out = append(out, r)
		}
	}
	if d.Lead == "" {
		out = append(out, theme.TextDim().Render("  you lead this team"))
	}
	out = append(out, v.tools(w)...)
	for _, n := range d.Notes {
		for _, l := range kit.WrapWords("note: "+n, w) {
			out = append(out, theme.TextMuted().Render(l))
		}
	}
	if v.change != nil {
		out = append(out, "", theme.TextStyle().Render("What should change?"))
		out = append(out, v.change.View(w)...)
	}
	return out
}
