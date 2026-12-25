package wizard

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/agentkit/starter"
	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// engineLater is the engine toggle's "leave it unset" choice.
const engineLater = "decide later"

// enginePreference orders detected CLIs for the default: the first one
// installed wins unless the user already configured an engine. Names not
// listed sort after, alphabetically.
var enginePreference = []string{"claude", "codex", "opencode", "cursor-agent", "copilot", "antigravity"}

func orderEngines(names []string) []string {
	rank := func(n string) int {
		for i, p := range enginePreference {
			if p == n {
				return i
			}
		}
		return len(enginePreference)
	}
	sort.SliceStable(names, func(i, j int) bool {
		ri, rj := rank(names[i]), rank(names[j])
		if ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
	return names
}

// custom is the team toggle's "pick roles and counts" choice (F-079).
const custom = "custom"

// Field order in the team form: the team choice, the engine, then one
// count per starter.Slots role (shown only for custom).
const (
	fieldTeam = iota
	fieldEngine
	fieldCounts
)

var countChoices = []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}

// teamStep offers a team to a workspace that has no employees yet:
// role counts (F-079) or a starter team (F-045), and picks the default
// engine from the CLIs found.
type teamStep struct {
	env       *Env
	templates []starter.Template
	form      *kit.Form
	engines   []string
	// detecting: DetectCLIs runs off the UI thread (it asks every CLI for
	// its version, seconds live); the engine row waits for its reply. gen
	// drops a reply meant for an earlier Enter.
	detecting bool
	gen       int
	draft     *draftView // F-190; nil = drafting is not available
}

// teamCLIsMsg carries DetectCLIs' answer back to the team step.
type teamCLIsMsg struct {
	gen      int
	versions map[string]string
}

func (*teamStep) ID() string    { return "team" }
func (*teamStep) Title() string { return "team" }

// Applies only to an existing workspace with an empty roster, so a
// re-run never offers to duplicate an existing team.
func (s *teamStep) Applies() bool {
	return s.env.Root != "" && (s.env.ApplyTeam != nil || s.env.ComposeTeam != nil) &&
		(s.env.RosterCount == nil || s.env.RosterCount() == 0)
}

func (s *teamStep) Enter() tea.Cmd {
	s.templates = starter.Templates()
	var slugs []string
	s.draft = nil
	if s.env.DraftTeam != nil {
		slugs = append(slugs, describe)
		s.draft = &draftView{env: s.env, open: s.env.DescribeTeam,
			in: kit.NewInput("", "a billing API in Go with a React dashboard; tests matter, I ship weekly")}
		s.draft.in.SetValue(s.briefWords())
		s.draft.installed = func() bool { return len(s.engines) > 0 }
		s.draft.detecting = func() bool { return s.detecting }
		s.draft.engine = func() string {
			if e := s.form.Values()[fieldEngine]; e != engineLater {
				return e
			}
			return ""
		}
	}
	if s.env.ComposeTeam != nil {
		slugs = append(slugs, custom)
	}
	pickTeam := 0
	if s.env.ApplyTeam != nil {
		for _, t := range s.templates {
			if t.Slug == "squad" && s.env.ComposeTeam == nil {
				pickTeam = len(slugs)
			}
			slugs = append(slugs, t.Slug)
		}
	}
	s.engines = s.engines[:0]
	fields := []kit.Field{
		kit.NewToggleField("team", slugs, pickTeam),
		s.engineField(),
	}
	if s.env.ComposeTeam != nil {
		def := starter.DefaultCounts()
		for _, sl := range starter.Slots {
			fields = append(fields, kit.NewToggleField(sl.Label, countChoices, def[sl.Role]))
		}
	}
	s.form = kit.NewForm("team", fields...)
	s.gen++
	s.detecting = s.env.DetectCLIs != nil
	if !s.detecting {
		return nil
	}
	gen, detect := s.gen, s.env.DetectCLIs
	return func() tea.Msg { return teamCLIsMsg{gen: gen, versions: detect()} }
}

// briefWords is what the project step already asked: what this is and
// what comes next. The description starts from it (F-209).
func (s *teamStep) briefWords() string {
	if s.env.LoadBrief == nil {
		return ""
	}
	b, ok := s.env.LoadBrief()
	if !ok {
		return ""
	}
	return strings.Join(strings.Fields(b.Summary+" "+b.Goals), " ")
}

// engineField is the engine toggle over the CLIs found so far, keeping an
// engine the user already configured.
func (s *teamStep) engineField() kit.Field {
	choices := append(append([]string(nil), s.engines...), engineLater)
	pick := 0
	for i, e := range s.engines {
		if "cli:"+e == s.env.Engine {
			pick = i
		}
	}
	return kit.NewToggleField("engine", choices, pick)
}

func (s *teamStep) Update(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(draftMsg); ok {
		if s.draft != nil {
			s.draft.update(m)
		}
		return nil
	}
	m, ok := msg.(teamCLIsMsg)
	if !ok || m.gen != s.gen {
		return nil
	}
	s.detecting = false
	s.engines = s.engines[:0]
	for name, ver := range m.versions {
		if ver != "" {
			s.engines = append(s.engines, name)
		}
	}
	orderEngines(s.engines)
	s.form.Fields[fieldEngine] = s.engineField()
	if len(s.engines) == 0 && s.isDescribe() && !s.draft.open {
		s.form.HandleKey("right") // nobody can write a draft: start on the choices that work
	}
	if s.draft != nil && s.draft.waiting != nil {
		s.draft.start(*s.draft.waiting)
		return s.TakeCmd()
	}
	return nil
}

// isDescribe reports the "describe it" choice (F-190).
func (s *teamStep) isDescribe() bool {
	return s.draft != nil && s.form.Values()[fieldTeam] == describe
}

// TakeCmd hands the shell the draft a key started.
func (s *teamStep) TakeCmd() tea.Cmd {
	if s.draft == nil {
		return nil
	}
	c := s.draft.queued
	s.draft.queued = nil
	return c
}

// SetRows tells the review how many rows it has.
func (s *teamStep) SetRows(n int) {
	if s.draft != nil {
		s.draft.rows = n
	}
}

// Leave cancels a running draft: nobody is there to read it.
func (s *teamStep) Leave() {
	if s.draft != nil && s.draft.running {
		s.draft.stop()
	}
}

// OwnKeys replaces the wizard's legend while the draft flow is open.
func (s *teamStep) OwnKeys() []string {
	if s.draft != nil && s.draft.open {
		return s.draft.keys()
	}
	return nil
}

func (s *teamStep) HandleKey(key string) Action {
	if s.draft != nil && s.draft.open {
		if s.draft.key(key) {
			return Next
		}
		return Stay
	}
	// Saving before detection lands would set no engine: enter waits,
	// esc still skips.
	if s.detecting && key == "enter" && !s.isDescribe() {
		return Stay
	}
	switch s.form.HandleKey(key) {
	case kit.FormCancel:
		return Skip
	case kit.FormSubmit:
		if s.isDescribe() {
			s.draft.open = true
			return Stay
		}
		return Next
	}
	// Count rows only matter for custom: tab skips them otherwise.
	if !s.isCustom() && s.form.Cur() >= fieldCounts && (key == "tab" || key == "shift+tab") {
		for s.form.Cur() != fieldTeam {
			s.form.HandleKey(key)
		}
	}
	return Stay
}

func (s *teamStep) CapturesText() bool { return s.draft != nil && s.draft.open }

func (s *teamStep) isCustom() bool { return s.form.Values()[fieldTeam] == custom }

// counts reads the role counts from the form.
func (s *teamStep) counts() starter.Counts {
	c := starter.Counts{}
	v := s.form.Values()
	for i, sl := range starter.Slots {
		if fieldCounts+i < len(v) {
			if n, err := strconv.Atoi(v[fieldCounts+i]); err == nil && n > 0 {
				c[sl.Role] = n
			}
		}
	}
	return c
}

func (s *teamStep) chosen() starter.Template {
	slug := s.form.Values()[fieldTeam]
	for _, t := range s.templates {
		if t.Slug == slug {
			return t
		}
	}
	return starter.Template{}
}

func (s *teamStep) Apply() error {
	if s.draft != nil && s.draft.open && s.draft.draft != nil {
		res, err := s.env.HireTeam(*s.draft.draft)
		if err != nil {
			s.draft.err = err.Error()
			return err
		}
		s.env.Changed = true
		if s.env.Suggested = nil; !s.draft.noTools {
			s.env.Suggested = s.draft.draft.Integrations
		}
		for _, r := range res {
			s.env.Applied = append(s.env.Applied,
				fmt.Sprintf("team %s created: %s", r.Team, strings.Join(r.Created, ", ")))
		}
	} else if s.isCustom() {
		res, err := s.env.ComposeTeam(s.counts())
		if err != nil {
			s.form.SetError(err.Error())
			return err
		}
		s.env.Changed = true
		for _, r := range res {
			s.env.Applied = append(s.env.Applied,
				fmt.Sprintf("team %s created: %s", r.Team, strings.Join(r.Created, ", ")))
		}
	} else {
		tpl := s.chosen()
		res, err := s.env.ApplyTeam(tpl.Slug)
		if err != nil {
			s.form.SetError(err.Error())
			return err
		}
		s.env.Changed = true
		s.env.Applied = append(s.env.Applied,
			fmt.Sprintf("team %s created: %s", res.Team, strings.Join(res.Created, ", ")))
	}
	if engine := s.form.Values()[fieldEngine]; engine != engineLater && s.env.SetEngine != nil {
		if err := s.env.SetEngine("cli:" + engine); err != nil {
			// The team exists now; keep the step open on the engine only.
			s.form.SetError("team created, but the default engine was not saved: " + err.Error())
			return err
		}
		if line := "default engine cli:" + engine; !slices.Contains(s.env.Applied, line) {
			s.env.Applied = append(s.env.Applied, line) // the CLI step may have said it already
		}
	}
	return nil
}

func (s *teamStep) View(w, f int) []string {
	if s.draft != nil && s.draft.open {
		return s.draft.view(w, f)
	}
	out := []string{theme.TextStyle().Render("Who's on your team?")}
	for _, l := range kit.WrapWords("Pick how many of each role you want, or a ready-made team. Change it any time in Settings → TEAMS.", w) {
		out = append(out, dim(l))
	}
	out = append(out, "")
	lines := formLines(s.form)
	// The count rows are hidden unless custom is chosen; custom shows
	// them as a role grid with −/+ steppers (F-093) instead of one
	// "[n]" toggle per row.
	rest := append([]string{}, lines[fieldCounts+len(starter.Slots):]...)
	out = append(out, lines[:fieldCounts]...)
	if s.isCustom() {
		out = append(out, s.roleGrid(w)...)
	}
	out = append(out, rest...)
	if s.detecting {
		out = append(out, dim(kit.SpinnerGlyph(f)+" checking which coding CLIs are installed…"))
	} else if len(s.engines) == 0 {
		out = append(out, "", warn("No coding CLI found on your PATH."),
			dim("Employees will wait until you install one and pick it in Settings."))
	} else {
		for _, l := range kit.WrapWords("coding CLIs found: "+strings.Join(s.engines, ", ")+" — ←/→ picks the default engine", w) {
			out = append(out, dim(l)) // many CLIs wrap instead of clipping
		}
	}
	if s.isDescribe() {
		out = append(out, "", theme.AccentText().Render("Tell DHI what you are building"))
		for _, l := range kit.WrapWords("It drafts a team for your project: roles, voices, skills and what each one owns. You review it before anyone is hired. Press enter to start, or ←/→ for ready-made teams.", w) {
			out = append(out, dim(l))
		}
		return out
	}
	if s.isCustom() {
		return append(out, s.customPreview()...)
	}
	tpl := s.chosen()
	out = append(out, "", theme.AccentText().Render(tpl.Name))
	for _, l := range kit.WrapWords(tpl.Description, w) {
		out = append(out, dim(l))
	}
	for _, e := range tpl.Employees {
		lead := ""
		if e.ID == tpl.Lead {
			lead = theme.WarningText().Render("  ★ lead")
		}
		out = append(out, fmt.Sprintf("  %s %s %s%s",
			theme.TextStyle().Render(fmt.Sprintf("%-8s", e.Name)),
			dim(fmt.Sprintf("%-9s", e.Role)),
			dim(e.Persona), lead))
	}
	if tpl.Lead == "you" {
		out = append(out, dim("  you lead this team"))
	}
	return out
}

// roleGrid renders the role counts as cells, two per row when wide:
// "leads  − 1 +". The focused cell carries the cursor and the view's
// hue; zero counts stay muted so the chosen roles stand out. ←/→ (the
// form's cycle keys) step the focused count.
func (s *teamStep) roleGrid(w int) []string {
	const cellW = 26
	cols := 1
	if w >= cellW*2+2 {
		cols = 2
	}
	vals := s.form.Values()
	cur := s.form.Cur()
	var out []string
	row := ""
	for i := range starter.Slots {
		f := fieldCounts + i
		label := s.form.Fields[f].Label
		v := vals[f]
		mark := " "
		lab := dim(fmt.Sprintf("%-10s", label))
		num := theme.TextMuted().Render(fmt.Sprintf("%2s", v))
		if v != "0" {
			num = theme.TextStyle().Bold(true).Render(fmt.Sprintf("%2s", v))
		}
		step := func(g string) string { return theme.TextMuted().Render(g) }
		if f == cur {
			mark = theme.GlyphCursor
			lab = theme.RailActive().Render(fmt.Sprintf("%-10s", label))
			step = func(g string) string { return theme.AccentText().Render(g) }
		}
		cell := lab + mark + step("−") + " " + num + " " + step("+")
		cell += strings.Repeat(" ", max(cellW-ansi.Width(cell), 0))
		row += cell
		if (i+1)%cols == 0 {
			out = append(out, strings.TrimRight(row, " "))
			row = ""
		}
	}
	if row != "" {
		out = append(out, row)
	}
	return out
}

// customPreview shows the teams the counts would create, one line each.
func (s *teamStep) customPreview() []string {
	c := s.counts()
	out := []string{"", theme.AccentText().Render(c.Summary())}
	tpls, err := starter.Compose(c, starter.Options{})
	if err != nil {
		return append(out, warn(err.Error()))
	}
	for _, t := range tpls {
		var who []string
		for _, e := range t.Employees {
			if e.ID == t.Lead {
				who = append(who, e.Name+" ★")
				continue
			}
			who = append(who, e.Name+" ("+e.Role+")")
		}
		line := "  " + theme.TextStyle().Render(t.Team) + dim("  "+strings.Join(who, ", "))
		if t.Lead == "you" {
			line += dim("  · you lead")
		}
		out = append(out, line)
	}
	return out
}
