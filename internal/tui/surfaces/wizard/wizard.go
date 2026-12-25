// Package wizard is DHI's first-run setup (F-043): a Gate that walks a
// list of Steps with an animated header, persists progress, and asks the
// program to relaunch when it changed anything the running services read
// at launch. Later phases register their own Steps; the core knows none.
package wizard

import (
	"context"
	"github.com/drjzlyan/dhi/internal/ansi"
	"slices"
	"strings"
	"time"

	"charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/agentkit/brief"
	"github.com/drjzlyan/dhi/internal/agentkit/library"
	"github.com/drjzlyan/dhi/internal/agentkit/starter"
	"github.com/drjzlyan/dhi/internal/agentkit/teamgen"
	"github.com/drjzlyan/dhi/internal/conventions"
	"github.com/drjzlyan/dhi/internal/gitcore"
	"github.com/drjzlyan/dhi/internal/settings"
	"github.com/drjzlyan/dhi/internal/setup"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// Action is a step's answer to a key.
type Action uint8

const (
	Stay Action = iota // keep the step open
	Next               // apply, then advance
	Back               // previous step
	Skip               // advance without applying
)

// Step is one screen of the wizard. Steps are created with the shared
// *Env and read it lazily, so a step's Applies can depend on what an
// earlier step did (e.g. the workspace now exists).
type Step interface {
	ID() string
	Title() string
	Applies() bool
	Enter() tea.Cmd
	HandleKey(key string) Action
	Update(msg tea.Msg) tea.Cmd
	// View renders the body; w is the content width, f the number of
	// animation frames since the step was entered (0 under reduced motion
	// the clock never runs, so f stays 0 and every step must render
	// complete there).
	View(w, f int) []string
	// Apply persists the step. A non-nil error keeps the step open and is
	// shown to the user.
	Apply() error
}

// Env carries the injected services and shared results. Funcs left nil
// disable the corresponding capability (the step explains why).
type Env struct {
	Version string
	CWD     string
	Root    string // workspace root; "" until one exists

	Discover      func(root string) []setup.MemberSpec
	InitWorkspace func(root string, members []setup.MemberSpec) ([]setup.MemberSpec, error)

	Identity    func(ctx context.Context) (gitcore.Identity, error) // nil: git unavailable
	SetIdentity func(ctx context.Context, id gitcore.Identity) error
	// SetIdentityLocal keeps the identity to this workspace's repos
	// instead (each member's .git/config, F-112); nil hides the choice.
	SetIdentityLocal func(ctx context.Context, id gitcore.Identity) error
	// SuggestIdentity finds candidates when none is set (F-083): the
	// repo's config and history, GitHub, the computer account.
	SuggestIdentity func(ctx context.Context) []gitcore.Suggestion

	Conventions     conventions.Config
	SaveConventions func(root string, c conventions.Config) error // root "" = user scope
	// LearnConventions infers commit/PR style from the repo (F-082); it
	// seeds the step only while the conventions are uncustomised.
	LearnConventions func() conventions.Inference

	// Team step (F-045). RosterCount nil = unknown (offer the step);
	// ApplyTeam nil hides it. DetectCLIs maps a CLI name to its version
	// ("" = not installed); SetEngine stores the workspace default engine.
	Engine string // the configured default engine ("cli:<name>" or "")

	// CLI step (F-046, F-110). CLIStatus lists the registered coding CLIs
	// with their detected state. CLIInstall is the package-manager command
	// that installs one on this machine (ok=false: guidance only);
	// RunInstall runs it after the user said yes, in their own terminal
	// (DHI steps aside so they see it and can answer prompts), and reports
	// the outcome through done. Either nil: guidance only.
	CLIStatus func() []CLIRow
	// ToolStatus lists the host tools for the tools step (F-114); nil
	// hides it. Installs share RunInstall.
	ToolStatus func() []ToolRow
	CLIInstall func(name string) (cmd string, ok bool)
	RunInstall func(name string, done func(error) tea.Msg) tea.Cmd

	// Integrations step (ADR-0043). SetupIntegration installs a vendor's
	// official plugin from the marketplace and gives it to who ("the bots
	// it fits" / "every bot" / "nobody yet"); it returns a short note of
	// what happened.
	IntegrationRows  func() []IntegrationRow
	SetupIntegration func(ctx context.Context, plugin, who string) (string, error)
	RosterCount      func() int
	DetectCLIs       func() map[string]string
	ApplyTeam        func(templateSlug string) (starter.Result, error)
	// You step (F-081): the user's profile, saved to the user config.
	// WhoName is the git name, for the preview only.
	Profile     settings.Profile
	SaveProfile func(p settings.Profile) error
	// ProfileSaved reports your config already has a profile: it is
	// yours in every workspace, so a new workspace does not ask (F-090).
	ProfileSaved bool
	WhoName      string

	// Project step (F-080): DetectBrief drafts the brief from the repo,
	// SaveBrief writes it, HasBrief reports one exists (nil = unknown).
	DetectBrief func() brief.Brief
	SaveBrief   func(b brief.Brief) error
	HasBrief    func() bool
	// LoadBrief reads the saved brief, so a re-run starts from it.
	LoadBrief func() (brief.Brief, bool)
	// ComposeTeam creates teams from role counts (F-079); nil hides
	// the custom choice.
	ComposeTeam func(c starter.Counts) ([]starter.Result, error)
	SetEngine   func(engine string) error
	// F-190: DraftTeam asks the engine for a team from a description (nil
	// hides the choice), CleanTeam validates an edited draft and HireTeam
	// writes it. DescribeTeam opens the step on the description.
	DraftTeam    func(ctx context.Context, engine string, req teamgen.Request) (teamgen.Draft, error)
	CleanTeam    func(teamgen.Draft) (teamgen.Draft, error)
	HireTeam     func(teamgen.Draft) ([]starter.Result, error)
	Library      func() *library.Store
	DescribeTeam bool
	// Suggested are the integrations the hired draft proposed (F-209); the
	// integrations step offers them first.
	Suggested []teamgen.Integration

	// Instructions step (F-090): what every employee should always do.
	// Instructions loads (yours, this workspace's); SaveInstructions
	// writes them for every workspace (everywhere) or this one. Nil hides
	// the step.
	Instructions     func() (mine, here []string)
	SaveInstructions func(lines []string, everywhere bool) error

	// Initiative step (F-210): whether the team does its read-only chores
	// without being asked. Nil SetInitiative hides the step.
	Initiative    func() bool
	SetInitiative func(on bool) error

	// Persist stores progress (user scope always, workspace scope when
	// root != ""). nil = progress is not remembered.
	Persist func(root string, s setup.State) error
	Now     func() time.Time

	// Tour (F-048): the done step offers a 2-minute walkthrough. StartTour
	// begins it in this process; QueueTour leaves a marker so the next
	// launch (after a relaunch) begins it. Both nil = no offer.
	StartTour     func()
	QueueTour     func() error
	TourRequested bool

	// Results, filled by steps.
	Changed bool     // something launch-time services read was modified
	Applied []string // one human line per applied change, for the summary
	Skipped []string // titles of the steps skipped this run, for the summary
}

// noteSkipped records (skip) or clears (applied) a step for the summary.
func (e *Env) noteSkipped(title string, skip bool) {
	out := e.Skipped[:0:0]
	for _, t := range e.Skipped {
		if t != title {
			out = append(out, t)
		}
	}
	if skip {
		out = append(out, title)
	}
	e.Skipped = out
}

func (e *Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// tickInterval matches the bootstrap spinner clock.
const tickInterval = 120 * time.Millisecond

type tickMsg struct{}

// Model is the wizard gate.
type Model struct {
	env   *Env
	steps []Step
	state setup.State
	zones []stepZone // the step bar's cells, from the last View (F-108)

	idx        int
	skipped    map[string]bool
	frame      int
	enterFrame int
	clockArmed bool

	width, height int
	finished      bool
	relaunch      bool
	pending       tea.Cmd

	// single runs one step from the checklist (Single): it records only
	// that step and never marks setup finished. onDone runs on close.
	single bool
	onDone func()

	saveErr string // the progress file could not be written (F-116)
}

// New builds the wizard over the given steps (in order) with prior state.
func New(env *Env, state setup.State, steps ...Step) *Model {
	m := &Model{env: env, steps: steps, state: state, skipped: map[string]bool{}}
	m.idx = m.firstApplicable(0)
	if m.idx >= len(m.steps) {
		m.finished = true
	}
	return m
}

// catchUpIDs are steps a finished setup can still owe: ones added after
// people first ran setup (M31), and the team, which waits on a workspace
// that may only appear later. Each is offered once, while it applies and
// was never applied or skipped (F-085).
var catchUpIDs = map[string]bool{"project": true, "you": true, "instructions": true, "team": true, "tools": true, "initiative": true}

// CatchUpSteps returns the steps a finished setup still owes the user,
// with the closing step; nil when there are none.
func CatchUpSteps(env *Env, version string, st setup.State) []Step {
	var out []Step
	var done Step
	for _, s := range DefaultSteps(env, version) {
		if s.ID() == "done" {
			done = s
			continue
		}
		if catchUpIDs[s.ID()] && s.Applies() && !st.Settled(s.ID()) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return append(out, done)
}

// DefaultSteps is the core P2 step list; later phases pass more to New.
func DefaultSteps(env *Env, version string) []Step {
	return []Step{
		&welcomeStep{env: env, version: version},
		&workspaceStep{env: env},
		&projectStep{env: env},
		&identityStep{env: env},
		&styleStep{env: env},
		&instructionsStep{env: env},
		&conventionsStep{env: env},
		&toolsStep{env: env},
		&cliStep{env: env},
		&teamStep{env: env},
		&integrationsStep{env: env},
		&initiativeStep{env: env},
		&doneStep{env: env},
	}
}

// NeedsRelaunch reports that the wizard changed launch-time state and the
// program should be restarted rather than continue in this process.
func (m *Model) NeedsRelaunch() bool { return m.relaunch }

func (m *Model) Finished() bool { return m.finished }

func (m *Model) Resize(w, h int) { m.width, m.height = w, h }

// TakeCmd drains a command queued by HandleKey (the shell calls it).
func (m *Model) TakeCmd() tea.Cmd {
	c := m.pending
	m.pending = nil
	return c
}

func (m *Model) Init() tea.Cmd {
	if m.idx < len(m.steps) {
		m.recall()
	}
	if m.finished {
		return nil
	}
	return tea.Batch(m.cur().Enter(), m.tick())
}

func (m *Model) cur() Step { return m.steps[m.idx] }

func (m *Model) firstApplicable(from int) int {
	for i := from; i < len(m.steps); i++ {
		if m.steps[i].Applies() {
			return i
		}
	}
	return len(m.steps)
}

func (m *Model) prevApplicable(from int) int {
	for i := from; i >= 0; i-- {
		if m.steps[i].Applies() {
			return i
		}
	}
	return -1
}

// tick arms the one animation clock; none runs under reduced motion.
func (m *Model) tick() tea.Cmd {
	if m.clockArmed || !theme.Motion || m.finished {
		return nil
	}
	m.clockArmed = true
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if m.finished {
		return nil
	}
	if _, ok := msg.(tickMsg); ok {
		m.clockArmed = false
		m.frame++
		return m.tick()
	}
	return m.cur().Update(msg)
}

func (m *Model) HandleKey(key string) bool {
	if m.finished {
		return false
	}
	// A step running something it cannot cancel (an install) owns the
	// screen: navigating away would orphan the result.
	busy := false
	if b, ok := m.cur().(interface{ Busy() bool }); ok {
		busy = b.Busy()
	}
	if busy {
		return true
	}
	// Option+← (alt+left) goes back too where no text is being typed:
	// ctrl+b is tmux's prefix (F-101).
	typing := false
	if c, ok := m.cur().(interface{ CapturesText() bool }); ok {
		typing = c.CapturesText()
	}
	if key == "alt+left" && !typing {
		key = "ctrl+b"
	}
	if l, ok := m.cur().(interface{ Leave() }); ok && (key == "ctrl+x" || key == "ctrl+b" && !m.single) {
		l.Leave()
	}
	switch key {
	case "ctrl+b":
		if !m.single {
			m.act(Back)
		}
		return true
	case "ctrl+x":
		if m.single { // one step: skipping setup is skipping this step
			m.act(Skip)
			return true
		}
		// Skipping setup skips every step still ahead, so a catch-up
		// run never comes back for them (F-085). Only steps that could run
		// now count: one waiting on a workspace (project, team) stays owed
		// and is offered once there is one.
		for i := m.idx; i < len(m.steps); i++ {
			if id := m.steps[i].ID(); id != "done" && !m.state.Has(id) && m.steps[i].Applies() {
				m.state.MarkSkipped(id, m.env.now())
			}
		}
		m.finish()
		return true
	}
	step := m.cur()
	m.act(step.HandleKey(key))
	// A step may start async work from a key (the CLI install); like the
	// gates themselves it queues the command for the shell to drain.
	if t, ok := step.(interface{ TakeCmd() tea.Cmd }); ok {
		m.pending = tea.Batch(m.pending, t.TakeCmd())
	}
	return true
}

// go_ applies a step's Action.
func (m *Model) act(a Action) {
	switch a {
	case Next:
		if err := m.cur().Apply(); err != nil {
			return // the step shows its own error and stays open
		}
		m.markApplied(m.cur().ID())
		m.env.noteSkipped(m.cur().Title(), false)
		m.advance(false)
	case Skip:
		m.advance(true)
	case Back:
		if p := m.prevApplicable(m.idx - 1); p >= 0 {
			m.idx = p
			m.enter()
		}
	}
}

func (m *Model) advance(skip bool) {
	// F-108: leaving a re-run of a step that was already done keeps its
	// record — esc means "leave it as it was", not "skip it".
	if skip && m.single && m.state.Has(m.cur().ID()) {
		m.close()
		return
	}
	if skip {
		m.skipped[m.cur().ID()] = true
		m.env.noteSkipped(m.cur().Title(), true)
		m.state.MarkSkipped(m.cur().ID(), m.env.now())
		m.persist()
	}
	if !skip {
		m.followUp()
	}
	if m.single && m.idx == len(m.steps)-1 {
		m.close()
		return
	}
	n := m.firstApplicable(m.idx + 1)
	if n >= len(m.steps) {
		m.finish()
		return
	}
	m.idx = n
	m.enter()
}

// followUp puts the integrations step after a hire that proposed some, in
// a run that would end without it (one step from the palette, catch-up).
func (m *Model) followUp() {
	if m.cur().ID() != "team" || len(m.env.Suggested) == 0 {
		return
	}
	for _, s := range m.steps[m.idx+1:] {
		if s.ID() == "integrations" {
			return
		}
	}
	if s := (&integrationsStep{env: m.env}); s.Applies() {
		m.steps = slices.Insert(m.steps, m.idx+1, Step(s))
	}
}

func (m *Model) enter() {
	m.enterFrame = m.frame
	delete(m.skipped, m.cur().ID())
	m.recall()
	m.pending = tea.Batch(m.pending, m.cur().Enter(), m.tick())
}

// recall tells a step whose default is a suggestion that it was answered.
func (m *Model) recall() {
	if s, ok := m.cur().(*initiativeStep); ok {
		s.asked = m.state.Has(s.ID())
	}
}

func (m *Model) markApplied(id string) {
	m.state.Mark(id, m.env.now())
	m.persist()
}

func (m *Model) persist() {
	if m.env.Persist != nil {
		if err := m.env.Persist(m.env.Root, m.state); err != nil {
			m.saveErr = "progress not saved (steps may come back): " + err.Error()
		} else {
			m.saveErr = ""
		}
	}
}

// finish ends the run. Changes that launch-time services read force a
// relaunch (no hot-swapping); otherwise the shell is released.
func (m *Model) finish() {
	m.state.Finished = true
	m.persist()
	if m.env.Changed {
		if m.env.TourRequested && m.env.QueueTour != nil {
			_ = m.env.QueueTour() // best effort: the tour is a courtesy
		}
		m.relaunch = true
		m.pending = tea.Quit
		return
	}
	if m.env.TourRequested && m.env.StartTour != nil {
		m.env.StartTour()
	}
	m.finished = true
}

// close ends a single-step run: the step is already recorded; a change
// launch-time services read relaunches, anything else hands back.
func (m *Model) close() {
	if m.env.Changed {
		m.relaunch = true
		m.pending = tea.Quit
		return
	}
	m.finished = true
	if m.onDone != nil {
		m.onDone()
	}
}

// View renders header (brand + stepper), the active step, and the key line.
func (m *Model) View() string {
	if m.finished || m.idx >= len(m.steps) {
		return ""
	}
	w := m.width - 8
	if w > 76 {
		w = 76
	}
	if w < 30 {
		w = 30
	}
	f := m.frame - m.enterFrame
	if r, ok := m.cur().(interface{ SetRows(int) }); ok {
		r.SetRows(m.height - 5) // the card's frame and heading take the rest
	}
	body := m.cur().View(w, f)

	// One card (F-093): the stepper heads it, the step fills it; the
	// keys live on the shell status row (Hints).
	lines := []string{kit.Stepper(m.stepItems(), w, m.frame), ""}
	title := "dhi setup"
	if m.single {
		// One step: no stepper, the task's own title and why head it.
		id := m.cur().ID()
		c := checklistCopy[id]
		lines = []string{theme.AccentText().Render(c.title) +
			theme.TextMuted().Render("  "+c.why+" · about "+c.est), ""}
		title = "set up"
	}
	lines = append(lines, body...)
	if m.saveErr != "" {
		lines = append(lines, "", theme.DangerText().Render(theme.GlyphCross+" "+m.saveErr))
	}
	card := kit.NewPanel(title, true)
	card.Boxed = true
	card.Width = w + 4
	card.SetContent(append(lines, "")...)
	var out string
	if len(lines)+3 > m.height { // a short terminal: no frame, no clip
		out = kit.Center(strings.Join(lines, "\n"), m.width, m.height)
	} else {
		out = kit.Center(card.View(), m.width, m.height)
	}
	m.recordStepZones(out, w)
	return out
}

// stepZone is one step's cells on the step bar, for clicks (F-108).
type stepZone struct {
	row, from, to int
	idx           int // index into m.steps
}

// recordStepZones finds the step bar in the rendered frame and records
// where each visible step's label sits, for clicks.
func (m *Model) recordStepZones(frame string, w int) {
	m.zones = m.zones[:0]
	if m.single {
		return
	}
	items, idxs := m.stepItemsIdx()
	bar := ansi.Strip(kit.Stepper(items, w, m.frame))
	if bar == "" {
		return
	}
	for row, l := range strings.Split(ansi.Strip(frame), "\n") {
		at := strings.Index(l, bar)
		if at < 0 {
			continue
		}
		rs := []rune(l)
		col := len([]rune(l[:at]))
		end := col + len([]rune(bar))
		// Each visible step is "<glyph> <label>"; find them in order.
		for i, it := range items {
			label := []rune(" " + it.Label)
			for c := col; c+1+len(label) <= end; c++ {
				if string(rs[c+1:c+1+len(label)]) == string(label) {
					m.zones = append(m.zones, stepZone{row: row, from: c, to: c + 1 + len(label), idx: idxs[i]})
					col = c + 1 + len(label)
					break
				}
			}
		}
		return
	}
}

// Click jumps to a step on the bar (F-108): any earlier step, or a later
// one that is already done. Clicks elsewhere do nothing.
func (m *Model) Click(x, y int) bool {
	if m.single || m.finished {
		return false
	}
	if b, ok := m.cur().(interface{ Busy() bool }); ok && b.Busy() {
		return false
	}
	for _, z := range m.zones {
		if y != z.row || x < z.from || x >= z.to || z.idx == m.idx {
			continue
		}
		if z.idx > m.idx && !m.state.Has(m.steps[z.idx].ID()) {
			return false
		}
		m.idx = z.idx
		m.enter()
		return true
	}
	return false
}

// Hints implements surfaces.HintProvider (ADR-0040): the wizard's keys
// on the shell status row, most important first.
func (m *Model) Hints() (string, []string) {
	return "", m.keys()
}

func (m *Model) keys() []string {
	var parts []string
	if m.finished || m.idx >= len(m.steps) {
		return nil
	}
	if k, ok := m.cur().(interface{ OwnKeys() []string }); ok {
		if own := k.OwnKeys(); own != nil {
			return own // a flow inside the step: the wizard's keys would lie
		}
	}
	if k, ok := m.cur().(interface{ Keys() []string }); ok {
		parts = k.Keys() // the step's own keys first
	}
	if m.single {
		if m.state.Has(m.cur().ID()) { // a re-run (F-108)
			return append(parts, "enter save", "esc leave as is")
		}
		return append(parts, "enter save", "esc skip")
	}
	parts = append(parts, "enter continue", "esc skip step")
	if m.prevApplicable(m.idx-1) >= 0 {
		parts = append(parts, "^b/"+kit.AltLabel("alt+←")+" back")
	}
	return append(parts, "^x skip setup")
}

func (m *Model) stepItems() []kit.StepItem {
	items, _ := m.stepItemsIdx()
	return items
}

// stepItemsIdx is stepItems with each item's index into m.steps.
func (m *Model) stepItemsIdx() ([]kit.StepItem, []int) {
	var items []kit.StepItem
	var idxs []int
	for i, s := range m.steps {
		// A step that no longer applies (the workspace now exists) stays
		// visible if it was done or skipped on the way here.
		doneBefore := i < m.idx && (m.state.Has(s.ID()) || m.skipped[s.ID()])
		if !s.Applies() && i != m.idx && !doneBefore {
			continue
		}
		st := kit.StepPending
		switch {
		case i == m.idx:
			st = kit.StepActive
		case m.skipped[s.ID()]:
			st = kit.StepSkipped
		case i < m.idx:
			st = kit.StepDone
		}
		items = append(items, kit.StepItem{Label: s.Title(), State: st})
		idxs = append(idxs, i)
	}
	return items, idxs
}
