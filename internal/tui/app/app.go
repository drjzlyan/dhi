// Package app implements the DHI shell: tab navigation, focus routing,
// global keybindings, help overlay, and the statusline.
package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/surfaces"
	"github.com/drjzlyan/dhi/internal/tui/theme"
	"github.com/drjzlyan/dhi/internal/tutorial"
)

// View-transition fade-in (F-012): a surface switch renders the new body
// dimmed for a couple of short frames before settling. Message-driven like
// every other DHI animation; reduced motion skips it entirely. Cadence
// lives in theme (F-026 P1).
var (
	transitionFrames   = theme.MotionFrames
	transitionInterval = theme.MotionInterval
)

type transitionMsg struct{}

// activityTickMsg advances the presence spinner while agents work.
type activityTickMsg struct{}

// activityInterval is the spinner cadence.
const activityInterval = 120 * time.Millisecond

var spinFrames = kit.SpinnerFrames

// Gate is a full-body takeover shown before normal surfaces (first-run
// bootstrap, boot gates). While the gate is active it owns Update/View
// and receives every key via HandleKey; global keys still quit, and
// once Finished() reports true the shell resumes ordinary routing
// permanently. A gate that never finishes blocks boot (ADR-0011).
type Gate interface {
	Init() tea.Cmd
	Resize(width, height int)
	Update(tea.Msg) tea.Cmd
	HandleKey(key string) bool
	View() string
	Finished() bool
}

// App is the root Bubble Tea model.
type App struct {
	status *kit.StatusLine // the last composed status row (click routing)

	toast      *kit.Toast // the floating announcement, nil = none (F-093)
	toastFrame int        // slide-in progress, 1..toastFrames
	toastSeq   int        // newest toast; stale ticks are ignored
	version    string
	surfaces   []surfaces.Surface
	active     int
	tabs       *kit.Tabs

	gate       Gate
	gateRan    bool
	queuedGate Gate               // started after the current input (QueueGate)
	crewDown   bool               // the roster's agents cannot start (F-185)
	setupGate  func() Gate        // palette "Run setup wizard" (F-043)
	commands   []surfaces.Command // app-wide palette commands cmd adds
	// setupItems/setupRun back the setup pill and palette entries.
	setupItems      func() []kit.ChecklistItem
	setupRun        func(id string)
	queuedToast     *kit.Toast // raised by Toast, shown by pollToasts
	optionExplained bool
	selecting       bool // select mode: the terminal owns the mouse (F-103)       // the Option-key toast was shown (F-101)

	coach     *coach // running tutorial lesson (F-048); nil = none
	tutorials []tutorial.Tutorial
	tutHooks  TutorialHooks

	transLeft int // fade-in frames remaining for the active surface

	width, height int
	showHelp      bool
	help          helpState
	quitting      bool
	transArmed    bool     // a fade frame tick is in flight
	blurred       bool     // the terminal window lost focus (focus reporting, F-117)
	quitAsk       []string // unsaved work listed by the quit guard (F-115); nil = closed
	quitErr       string   // why "save all" failed

	// activity reports in-flight agent turns for the presence chip;
	// nil hides the chip. spin advances the spinner frame; armed marks a
	// pending activity tick (so one chain runs at a time).
	activity func() int
	spin     int
	armed    bool

	// palette is the open command palette (ctrl+p); nil when closed.
	palette *kit.Palette

	// onBackground receives the terminal's background darkness once at
	// startup (F-055); nil skips the query.
	onBackground func(dark bool)
}

// SetBackgroundHook asks the terminal for its background color at start
// and hands fn whether it is dark (the initial theme follows it unless
// the user chose one).
func (a *App) SetBackgroundHook(fn func(dark bool)) { a.onBackground = fn }

// New wires the shell around an ordered surface registry (index i answers
// key strconv.Itoa(i+1)).
func New(version string, regs ...surfaces.Surface) *App {
	a := &App{version: version, surfaces: regs}
	pairs := make([][2]string, len(regs))
	for i, s := range regs {
		pairs[i] = [2]string{s.Meta().ID, s.Meta().Title}
	}
	a.tabs = kit.NewTabs(pairs...)
	for _, s := range regs {
		if em, ok := s.(surfaces.Emitter); ok {
			em.SetEmitter(func(event string) { a.observe("do:" + event) })
		}
	}
	if len(regs) > 0 {
		theme.SetSurface(regs[0].Meta().ID)
	}
	return a
}

// Active returns the focused surface.
func (a *App) Active() surfaces.Surface { return a.surfaces[a.active] }

// SetActivity installs the agent-activity source behind the tab-bar
// presence chip ("⠹ 2 agents working"). Call before Init.
func (a *App) SetActivity(fn func() int) { a.activity = fn }

// SetCrewDown marks a roster whose agents cannot start (F-185).
func (a *App) SetCrewDown(down bool) { a.crewDown = down }

// activityChip renders the presence chip, "" when nothing is running.
func (a *App) activityChip() string {
	if a.crewDown { // F-185: a team that cannot start says so everywhere
		return theme.WarningText().Render(theme.GlyphDiamond + " agents can't start ")
	}
	if a.activity == nil {
		return ""
	}
	n := a.activity()
	if n <= 0 {
		return ""
	}
	glyph := theme.GlyphBusy // reduced motion: a static glyph, no ticking
	if theme.Motion {
		glyph = spinFrames[a.spin%len(spinFrames)]
	}
	noun := "agent working"
	if n > 1 {
		noun = fmt.Sprintf("%d agents working", n)
	} else {
		noun = "1 " + noun
	}
	return theme.Badge(theme.BadgeBusy).Render(" " + glyph + " " + noun + " ") // a busy badge (F-096)
}

// activityCmd arms the spinner tick chain when agents are working and
// motion is on; at most one chain runs.
func (a *App) activityCmd() tea.Cmd {
	if a.activity == nil || a.armed || !theme.Motion || a.activity() <= 0 {
		return nil
	}
	a.armed = true
	return tea.Tick(activityInterval, func(time.Time) tea.Msg { return activityTickMsg{} })
}

// SetGate installs a launch gate (e.g. a blocked boot). Call
// before Init.
func (a *App) SetGate(g Gate) { a.gate = g }

// gateActive reports whether the gate currently owns the body.
func (a *App) gateActive() bool { return a.gate != nil && !a.gateRan }

// Init satisfies tea.Model; every surface gets its Init cmd.
func (a *App) Init() tea.Cmd {
	var cmds []tea.Cmd
	if a.gate != nil {
		cmds = append(cmds, a.gate.Init())
	}
	for _, s := range a.surfaces {
		if c := s.Init(); c != nil {
			cmds = append(cmds, c)
		}
	}
	if a.onBackground != nil {
		cmds = append(cmds, tea.RequestBackgroundColor)
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

// EditorRequest is an agent-requested editor action routed through the
// Update loop (ADR-0023): the runtime's editor seam sends it and blocks
// on Reply. Paths are absolute; the seam resolves VPaths before sending.
type EditorRequest struct {
	Op    string // "open" | "reveal" | "apply" | "context" | "propose" | "lsp" | "install"
	Paths []string
	// Path/Old/New/All carry an "apply" edit.
	Path string
	Old  string
	New  string
	All  bool
	// Op "lsp" carries the LSP verb + position/argument.
	LSPOp string
	Line  int
	Col   int
	Arg   string
	// Op "propose" carries the suggestion note and proposing agent.
	Note  string
	From  string
	Reply chan EditorReply
}

// EditorReply is the result of an EditorRequest.
type EditorReply struct {
	Text string // "lsp" results
	Err  string
}

// handleEditorRequest performs one agent editor action on the UI loop.
func (a *App) handleEditorRequest(r EditorRequest) {
	var errStr string
	// LSP calls can block on the server, so they run off the UI loop and
	// answer on the reply channel when done (ADR-0023).
	if r.Op == "lsp" {
		go func(req EditorRequest) {
			text, err := a.lspInEditor(req)
			reply := EditorReply{Text: text}
			if err != nil {
				reply.Err = err.Error()
			}
			if req.Reply != nil {
				req.Reply <- reply
			}
		}(r)
		return
	}
	switch r.Op {
	case "open", "reveal":
		if !a.OpenInEditor(r.Paths) {
			errStr = "the editor could not open what was asked for"
		}
	case "apply":
		errStr = a.applyInEditor(r.Path, r.Old, r.New, r.All)
	case "install":
		// The install card waits in the editor; the toast says where, so
		// whatever the user is doing is not interrupted (F-113).
		if !a.installInEditor(r.Arg) {
			errStr = "the editor cannot install " + r.Arg
		} else {
			a.Toast(kit.Toast{Kind: kit.ToastWarning, Title: "Agents are waiting for " + r.Arg,
				Detail: "the install card is open in the Editor" + a.viewKey("editor")})
		}
	case "context", "propose", "debug":
		text, err := a.pairInEditor(r)
		if err != nil {
			errStr = err.Error()
		}
		if r.Reply != nil {
			r.Reply <- EditorReply{Text: text, Err: errStr}
		}
		return
	default:
		errStr = "unknown editor request " + r.Op
	}
	if r.Reply != nil {
		r.Reply <- EditorReply{Err: errStr}
	}
}

// pairInEditor routes a pair-programming request (F-038) to the editor
// surface: "context" reads the human's position, "propose" queues a
// suggestion for their review.
func (a *App) pairInEditor(r EditorRequest) (string, error) {
	for _, s := range a.surfaces {
		if s.Meta().ID != "editor" {
			continue
		}
		if r.Op == "debug" {
			dbg, ok := s.(interface{ DebugState() (string, error) })
			if !ok {
				return "", fmt.Errorf("editor does not expose a debugger")
			}
			return dbg.DebugState()
		}
		pr, ok := s.(interface {
			Context() (string, error)
			Propose(abs, old, new, note, from string) error
		})
		if !ok {
			return "", fmt.Errorf("editor does not support pair programming")
		}
		if r.Op == "context" {
			return pr.Context()
		}
		return "", pr.Propose(r.Path, r.Old, r.New, r.Note, r.From)
	}
	return "", fmt.Errorf("editor surface unavailable")
}

// lspInEditor routes one LSP verb to the editor surface (ADR-0023).
func (a *App) lspInEditor(r EditorRequest) (string, error) {
	for _, s := range a.surfaces {
		if s.Meta().ID != "editor" {
			continue
		}
		caller, ok := s.(interface {
			LSPCall(context.Context, string, string, int, int, string) (string, error)
		})
		if !ok {
			return "", fmt.Errorf("editor cannot serve LSP requests")
		}
		return caller.LSPCall(context.Background(), r.LSPOp, r.Path, r.Line, r.Col, r.Arg)
	}
	return "", fmt.Errorf("editor surface unavailable")
}

// Update routes messages: gate → global keys → surface keys; broadcast
// resizes.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if tc, ok := a.toastMsg(msg); ok {
		return a, tc
	}
	m, cmd := a.update(msg)
	if tc := a.pollToasts(); tc != nil {
		cmd = tea.Batch(cmd, tc)
	}
	if c, ok := a.Active().(surfaces.Copier); ok {
		if text, ok := c.TakeCopy(); ok {
			cmd = tea.Batch(cmd, kit.Copy(text))
		}
	}
	if tc := a.armTransition(); tc != nil {
		cmd = tea.Batch(cmd, tc)
	}
	// Work a surface queued outside a key (an agent's open request, a
	// cross-view jump) starts now rather than at the next keypress.
	for _, s := range a.surfaces {
		if cs, ok := s.(surfaces.CmdSource); ok {
			if qc := cs.TakeCmd(); qc != nil {
				cmd = tea.Batch(cmd, qc)
			}
		}
	}
	if ac := a.activityCmd(); ac != nil {
		if cmd == nil {
			return m, ac
		}
		return m, tea.Batch(cmd, ac)
	}
	return m, cmd
}

func (a *App) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case activityTickMsg:
		a.armed = false
		a.spin++
		return a, nil // Update re-arms while agents are still working

	case EditorRequest:
		a.handleEditorRequest(msg)
		return a, nil

	case tea.FocusMsg:
		a.blurred = false
		return a, nil
	case tea.BlurMsg:
		a.blurred = true
		return a, nil

	case tea.BackgroundColorMsg:
		if a.onBackground != nil {
			a.onBackground(msg.IsDark())
		}
		return a, nil

	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		for _, s := range a.surfaces {
			s.Resize(a.bodyWidth(), a.bodyHeight())
		}
		if a.gate != nil {
			a.gate.Resize(a.bodyWidth(), a.bodyHeight())
		}
		return a, nil

	case tea.KeyPressMsg:
		if a.selecting { // select mode: any key ends it; esc only ends it
			a.selecting = false
			if k := keyString(msg); k == "esc" || k == "enter" {
				return a, nil
			}
		}
		// F-101: one spelling per key whatever the terminal sent (Option
		// characters, ESC b/f). A gate is all fields, so it is "typing".
		key, option := kit.NormalizeKey(keyString(msg),
			a.gateActive() || a.palette != nil || a.showHelp || a.activeCapturesInput(), a.activeRawKeys())
		if option {
			a.explainOptionKey()
		}
		if a.gateActive() {
			switch key {
			case "ctrl+c", "ctrl+q":
				return a, a.requestQuit()
			}
			a.gate.HandleKey(key) // the gate owns all other input
			// A key may START work (bootgate confirm → install): gates
			// cannot return commands from HandleKey, so they queue one
			// and the shell drains it here.
			var cmd tea.Cmd
			if cg, ok := a.gate.(interface{ TakeCmd() tea.Cmd }); ok {
				cmd = cg.TakeCmd()
			}
			// A key can also be the thing that finishes the gate (the
			// setup wizard's last enter); without a timer running there
			// would be no later message to notice it.
			return a, a.releaseGate(cmd)
		}
		if a.quitAsk != nil {
			return a, a.quitKey(key)
		}
		if a.coachActive() && a.coachKey(key) {
			return a, nil
		}
		if a.palette != nil {
			return a, tea.Batch(a.paletteKey(key), a.takeQueuedGate()) // a pick may open a dialog
		}
		if a.showHelp {
			switch key {
			case "ctrl+c", "ctrl+q":
				return a, a.requestQuit()
			}
			a.helpKey(key) // the overlay is modal while open
			return a, nil
		}
		// F-058 remaps: chords always; plain keys only while nothing is
		// taking text (a remapped "x" must still type an x). Applied
		// after the gate, coach, palette and help, whose keys are fixed:
		// a remap of ctrl+k must not stop ctrl+k moving up the palette.
		if strings.Contains(key, "+") || !a.activeCapturesInput() {
			key = kit.LogicalKey(key)
		}
		if key == "ctrl+p" {
			a.openPalette()
			return a, nil
		}
		if cmd, handled := a.handleGlobal(key, a.activeCapturesInput()); handled {
			// A view switch can bring up work the new view starts (CREW's
			// refresh, F-189).
			return a, tea.Batch(cmd, a.drainSurfaceCmd())
		}
		a.Active().HandleKey(key)
		return a, a.drainSurfaceCmd()

	case tea.PasteMsg:
		return a, a.paste(msg.Content)

	case ToastMsg:
		a.Toast(kit.Toast(msg))
		return a, nil

	case kit.CopiedMsg:
		t := kit.Toast{Kind: kit.ToastSuccess, Title: "Copied", Detail: kit.Count(msg.Chars, "character")}
		if msg.Err != nil {
			t = kit.Toast{Kind: kit.ToastWarning, Title: "Copied with the terminal only",
				Detail: "the system clipboard tool failed: " + msg.Err.Error()}
		}
		a.Toast(t)
		return a, nil

	case tea.MouseWheelMsg:
		if a.gateActive() {
			return a, nil
		}
		m := msg.Mouse()
		dy := -1
		if m.Button == tea.MouseWheelDown {
			dy = 1
		}
		if wh, ok := a.Active().(interface{ Wheel(dy int) bool }); ok {
			wh.Wheel(dy)
		}
		return a, nil

	case tea.MouseMotionMsg:
		// Cell-motion mode reports motion only while a button is held:
		// a drag (F-103) — the editor turns it into a selection.
		if !a.gateActive() {
			m := msg.Mouse()
			if d, ok := a.Active().(interface{ Drag(x, y int) bool }); ok {
				d.Drag(m.X, m.Y-1)
			}
		}
		return a, nil

	case tea.MouseReleaseMsg:
		if !a.gateActive() {
			m := msg.Mouse()
			if d, ok := a.Active().(interface{ Release(x, y int) bool }); ok {
				d.Release(m.X, m.Y-1)
			}
		}
		return a, nil

	case tea.MouseClickMsg:
		if a.gateActive() {
			// A gate may take clicks (the wizard's step bar, F-108).
			m := msg.Mouse()
			if c, ok := a.gate.(interface{ Click(x, y int) bool }); ok && m.Y > 0 {
				c.Click(m.X, m.Y-1)
				var cmd tea.Cmd
				if cg, ok := a.gate.(interface{ TakeCmd() tea.Cmd }); ok {
					cmd = cg.TakeCmd()
				}
				return a, a.releaseGate(cmd)
			}
			return a, nil
		}
		m := msg.Mouse()
		a.handleClick(m.X, m.Y)
		return a, a.drainSurfaceCmd() // a click can act like a key (hint bar)

	case transitionMsg:
		a.transArmed = false
		if a.transLeft > 0 {
			a.transLeft--
			return a, a.transitionCmd()
		}
		return a, nil

	default:
		// Every surface gets every background message (ADR-0045): each
		// re-arms its own listener only in its own Update, so delivering
		// to the visible one alone ended the others' event chains for the
		// session (F-115). Message types are package-private, so a surface
		// ignores what is not its own.
		cmds := make([]tea.Cmd, 0, len(a.surfaces)+1)
		if a.gateActive() {
			cmds = append(cmds, a.releaseGate(a.gate.Update(msg)))
		}
		for _, s := range a.surfaces {
			cmds = append(cmds, s.Update(msg))
		}
		return a, tea.Batch(cmds...)
	}
}

// keyString is the key as surfaces see it. Bubble Tea names the space bar
// "space", which no text input would accept as a character (every one
// takes single printable runes), so spaces could not be typed in forms,
// composers or the editor's insert mode. A bare space is passed as " ";
// chords (ctrl+space) keep their names.
func keyString(msg tea.KeyPressMsg) string {
	if msg.Code == tea.KeySpace && msg.Mod == 0 {
		return " "
	}
	return msg.String()
}

// releaseGate hands the body back to the shell once the gate reports
// Finished, batching cmd with the fade-in. The handoff fades in like a
// surface switch (F-012); reduced motion keeps it a hard cut.
func (a *App) releaseGate(cmd tea.Cmd) tea.Cmd {
	if !a.gateActive() || !a.gate.Finished() {
		return cmd
	}
	a.gateRan = true
	a.startTransition()
	if c := a.transitionCmd(); c != nil {
		if cmd == nil {
			return c
		}
		return tea.Batch(cmd, c)
	}
	return cmd
}

// StartGate installs g as the active gate from a running shell (the
// palette's "Run setup wizard") and returns its Init command.
func (a *App) StartGate(g Gate) tea.Cmd {
	a.gate, a.gateRan = g, false
	a.palette = nil
	g.Resize(a.bodyWidth(), a.bodyHeight())
	return g.Init()
}

// SetSetupGate registers the factory behind the palette's "Run setup
// wizard"; nil hides the entry.
func (a *App) SetSetupGate(f func() Gate) { a.setupGate = f }

// AddCommand adds an app-wide palette command (e.g. "Reload shell
// environment", F-109).
func (a *App) AddCommand(c surfaces.Command) { a.commands = append(a.commands, c) }

// activeCapturesInput reports whether the focused surface is collecting
// free text (surfaces.InputCapturer); such a surface owns plain keys.
func (a *App) activeCapturesInput() bool {
	c, ok := a.Active().(surfaces.InputCapturer)
	return ok && c.CapturesInput()
}

// maxPaste bounds one paste: anything larger is a file, not a field value.
const maxPaste = 1 << 20

// paste delivers a bracketed paste (cmd+v, ctrl+shift+v) to whatever has
// the keyboard — gate, palette, help filter, or the active surface — as
// one "paste:<text>" key that every DHI field understands (F-103). It
// never passes through key normalization, remaps or global bindings, and
// its content is never logged, flashed or recorded: a pasted secret
// reaches only the field it was pasted into.
func (a *App) paste(text string) tea.Cmd {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if text == "" {
		return nil
	}
	if len(text) > maxPaste {
		a.Toast(kit.Toast{Kind: kit.ToastWarning, Title: "Paste too large",
			Detail: fmt.Sprintf("%d KB; open it as a file instead", len(text)/1024)})
		return nil
	}
	key := "paste:" + text
	switch {
	case a.gateActive():
		a.gate.HandleKey(key)
		var cmd tea.Cmd
		if cg, ok := a.gate.(interface{ TakeCmd() tea.Cmd }); ok {
			cmd = cg.TakeCmd()
		}
		return a.releaseGate(cmd)
	case a.palette != nil:
		return tea.Batch(a.paletteKey(key), a.drainSurfaceCmd())
	case a.showHelp:
		if a.help.filtering {
			a.helpKey(key)
		}
		return nil
	}
	a.Active().HandleKey(key)
	return a.drainSurfaceCmd()
}

// activeRawKeys reports a focused terminal: its program receives keys
// exactly as pressed (readline needs ESC b, vim needs ¡ as typed).
func (a *App) activeRawKeys() bool {
	t, ok := a.Active().(surfaces.AltDigitTaker)
	return ok && t.TakesAltDigits()
}

// explainOptionKey tells the user once per session why Option+digit
// worked as a view switch but types characters elsewhere (F-101).
func (a *App) explainOptionKey() {
	if a.optionExplained {
		return
	}
	a.optionExplained = true
	a.Toast(kit.Toast{Kind: kit.ToastInfo, Title: "Option keys work as alt here",
		Detail: "For Option in text and the terminal, turn on Option as Meta (? → Keyboard)"})
}

// altDigit parses "alt+1".."alt+9".
func altDigit(key string) (int, bool) {
	d, ok := strings.CutPrefix(key, "alt+")
	if !ok || len(d) != 1 || d[0] < '1' || d[0] > '9' {
		return 0, false
	}
	return int(d[0] - '0'), true
}

func (a *App) handleGlobal(key string, capturing bool) (tea.Cmd, bool) {
	// A focused terminal owns ctrl+c (it interrupts the running program,
	// F-061); ctrl+q always quits DHI.
	if key == "ctrl+c" {
		if ct, ok := a.Active().(surfaces.CtrlCTaker); ok && ct.TakesCtrlC() {
			return nil, false
		}
	}
	switch key {
	case "ctrl+c", "ctrl+q":
		return a.requestQuit(), true
	}
	// alt+1..9 switch views from anywhere, even mid-typing in a buffer,
	// unless the surface uses them itself (ADR-0041).
	if n, ok := altDigit(key); ok && n <= len(a.surfaces) {
		if t, takes := a.Active().(surfaces.AltDigitTaker); !takes || !t.TakesAltDigits() {
			a.goTo(n - 1)
			return a.transitionCmd(), true
		}
	}
	if capturing {
		return nil, false // typing: digits, "?" and tab belong to the surface
	}
	switch key {
	case "?", "ctrl+/", "ctrl+_": // many terminals send ctrl+_ for ctrl+/
		a.openHelp()
		return nil, true
	case "tab":
		a.selectSurface((a.active + 1) % len(a.surfaces))
		return a.transitionCmd(), true
	case "shift+tab":
		a.selectSurface((a.active - 1 + len(a.surfaces)) % len(a.surfaces))
		return a.transitionCmd(), true
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		n, _ := strconv.Atoi(key)
		if n <= len(a.surfaces) {
			a.goTo(n - 1)
			return a.transitionCmd(), true
		}
	}
	return nil, false
}

// paletteKey routes a key to the open palette; a pick runs its command.
func (a *App) paletteKey(key string) tea.Cmd {
	picked, closed := a.palette.HandleKey(key)
	if !closed {
		return nil
	}
	a.palette = nil
	if picked == nil {
		return nil
	}
	if run, ok := picked.Data.(func() tea.Cmd); ok && run != nil {
		return run()
	}
	return nil
}

// openPalette builds the context-aware command list: the shell's global
// commands first, then whatever the active surface offers right now.
func (a *App) openPalette() {
	var items []kit.PaletteItem
	add := func(group, title, hint string, run func() tea.Cmd) {
		items = append(items, kit.PaletteItem{Group: group, Title: title, Hint: hint, Data: run})
	}
	// Actions for what is in front of you come before places to go (F-188).
	if cp, ok := a.Active().(surfaces.CommandProvider); ok {
		for _, c := range cp.Commands() {
			c := c
			add(c.Group, c.Title, c.Hint, c.Run)
		}
	}
	for i, s := range a.surfaces {
		i := i
		hint := ""
		if i < 9 {
			hint = strconv.Itoa(i + 1)
		}
		add("Go to", s.Meta().Title, hint, func() tea.Cmd {
			a.selectSurface(i)
			return a.transitionCmd()
		})
	}
	if _, _, ok := a.setupPending(); ok {
		add("Setup", "Continue setup", "", func() tea.Cmd { a.setupNext(); return a.takeQueuedGate() })
	}
	if a.setupItems != nil && a.setupRun != nil {
		for _, it := range a.setupItems() {
			id := it.ID
			add("Setup", "Set up: "+it.Title, "", func() tea.Cmd { a.setupRun(id); return a.takeQueuedGate() })
		}
	}
	if a.setupGate != nil {
		add("Setup", "Run setup wizard", "", func() tea.Cmd { return a.StartGate(a.setupGate()) })
	}
	if a.activity != nil {
		add("Go to", "Live crew: who is working on what", "", func() tea.Cmd { a.ShowCrew(); return a.transitionCmd() })
	}
	for _, c := range a.commands {
		add(c.Group, c.Title, c.Hint, c.Run)
	}
	add("", "Show keyboard help", "?", func() tea.Cmd { a.openHelp(); return nil })
	add("", "Select text with the mouse", "", func() tea.Cmd { a.selecting = true; return nil })
	a.coachCommands(add)
	add("", "Quit DHI", "ctrl+c", a.requestQuit)
	a.palette = kit.NewPalette(items)
	a.observe("palette")
}

// Show opens a view by its id; false when there is none.
func (a *App) Show(id string) bool {
	for i, s := range a.surfaces {
		if s.Meta().ID == id {
			a.selectSurface(i)
			return true
		}
	}
	return false
}

// viewKey names the key that opens a view, " (alt+2)"; "" when unknown.
func (a *App) viewKey(id string) string {
	for i, s := range a.surfaces {
		if s.Meta().ID == id {
			return " (" + kit.AltLabel(fmt.Sprintf("alt+%d", i+1)) + ")"
		}
	}
	return ""
}

// goTo is a view asked for by its number or its tab: asked for again, it
// goes to its first screen (1 always leads back to the office).
func (a *App) goTo(i int) {
	if i == a.active {
		if h, ok := a.Active().(interface{ Home() }); ok {
			h.Home()
		}
		return
	}
	a.selectSurface(i)
}

func (a *App) selectSurface(i int) {
	if a.tabs.SetActive(i) {
		a.active = i
		theme.SetSurface(a.Active().Meta().ID)
		a.startTransition()
		a.observe("view:" + a.Active().Meta().ID)
	}
}

// startTransition begins the fade-in on the newly active surface;
// reduced motion (F-012) leaves transLeft at zero — an instant swap.
func (a *App) startTransition() {
	if theme.Motion {
		a.transLeft = transitionFrames
	}
}

// armTransition is the frame tick for a fade no path armed yet: every
// way of switching views (click, agent request, cross-view jump) starts
// one, and without a tick the view stayed dimmed (F-115).
func (a *App) armTransition() tea.Cmd {
	if a.transArmed {
		return nil
	}
	return a.transitionCmd()
}

// transitionCmd arms the next fade frame while one is in flight.
func (a *App) transitionCmd() tea.Cmd {
	if a.transLeft <= 0 {
		return nil
	}
	a.transArmed = true
	return tea.Tick(transitionInterval, func(time.Time) tea.Msg { return transitionMsg{} })
}

// OpenInEditor hands file paths to the editor surface: buffers open
// preloaded and focus switches across. It is the F-005 "open in editor"
// completion seam; returns false when no editor surface accepts them.
func (a *App) OpenInEditor(paths []string) bool {
	for i, s := range a.surfaces {
		if s.Meta().ID != "editor" {
			continue
		}
		op, ok := s.(interface {
			OpenPaths(...string) int
		})
		if !ok {
			return false
		}
		opened := op.OpenPaths(paths...)
		if opened > 0 {
			a.selectSurface(i)
		}
		return opened > 0
	}
	return false
}

// OpenWorktreeInEditor shows a task worktree as an editor tree root and
// switches to the editor (F-073 take-it flow).
func (a *App) OpenWorktreeInEditor(label, dir string) bool {
	for i, s := range a.surfaces {
		if s.Meta().ID != "editor" {
			continue
		}
		op, ok := s.(interface{ OpenWorktree(label, dir string) bool })
		if !ok || !op.OpenWorktree(label, dir) {
			return false
		}
		a.selectSurface(i)
		return true
	}
	return false
}

// applyInEditor routes an agent edit to the editor surface (ADR-0023);
// "" means success, else a named error.
func (a *App) applyInEditor(abs, old, new string, all bool) string {
	for _, s := range a.surfaces {
		if s.Meta().ID != "editor" {
			continue
		}
		ap, ok := s.(interface {
			ApplyReplace(string, string, string, bool) error
		})
		if !ok {
			return "editor cannot apply edits"
		}
		if err := ap.ApplyReplace(abs, old, new, all); err != nil {
			return err.Error()
		}
		return ""
	}
	return "editor surface unavailable"
}

// installInEditor opens the editor's install card for tool.
func (a *App) installInEditor(tool string) bool {
	for _, s := range a.surfaces {
		if s.Meta().ID != "editor" {
			continue
		}
		if in, ok := s.(interface{ AskInstall(string) bool }); ok {
			return in.AskInstall(tool)
		}
	}
	return false
}

// FocusEditorChat opens the editor's chat sidebar focused (the F-016
// approval jump). Returns false when no editor surface exposes a chat.
func (a *App) FocusEditorChat() bool {
	for i, s := range a.surfaces {
		if s.Meta().ID != "editor" {
			continue
		}
		f, ok := s.(interface{ FocusChat() bool })
		if !ok {
			return false
		}
		if f.FocusChat() {
			a.selectSurface(i)
			return true
		}
	}
	return false
}

// OpenNewTask jumps to the Workspace with its new-task dialog open.
func (a *App) OpenNewTask() bool {
	for i, s := range a.surfaces {
		if f, ok := s.(interface{ OpenNewTask() bool }); ok && f.OpenNewTask() {
			a.selectSurface(i)
			return true
		}
	}
	return false
}

// SetSetup wires the setup checklist (F-098): items feed the "setup N/M"
// status pill (shown while steps are pending) and one palette entry per
// step, so every step — skipped and done ones too — is a keystroke away;
// run opens one step by id.
func (a *App) SetSetup(items func() []kit.ChecklistItem, run func(id string)) {
	a.setupItems, a.setupRun = items, run
}

// ToastMsg raises a toast from outside the UI loop (program.Send): a
// sign-in waiting in the browser, a background install (F-106).
type ToastMsg kit.Toast

// Toast shows t now, as if a surface had raised it.
func (a *App) Toast(t kit.Toast) { a.queuedToast = &t }

// QueueGate starts g after the current input is handled: surfaces start
// a gate from a key or click (the start page's setup steps, F-098), and
// HandleKey cannot return the gate's Init command.
func (a *App) QueueGate(g Gate) { a.queuedGate = g }

// StartLesson begins the named tutorial; false when it is unknown.
func (a *App) StartLesson(slug string) bool {
	for _, t := range a.tutorials {
		if t.Slug == slug {
			a.StartTutorial(t)
			return true
		}
	}
	return false
}

// SelectReviewer jumps the reviewer surface to one review card (the
// F-016 in-review jump). Returns false when unknown or unavailable.
func (a *App) SelectReviewer(id string) bool {
	for i, s := range a.surfaces {
		if s.Meta().ID != "reviewer" {
			continue
		}
		sel, ok := s.(interface {
			SelectReview(string) bool
		})
		if !ok {
			return false
		}
		if sel.SelectReview(id) {
			a.selectSurface(i)
			return true
		}
	}
	return false
}

// SelectProposal jumps the ideator surface to one pending proposal (the
// F-033 inbox jump). Returns false when unknown or unavailable.
func (a *App) SelectProposal(id int) bool {
	for i, s := range a.surfaces {
		if s.Meta().ID != "ideator" {
			continue
		}
		sel, ok := s.(interface {
			SelectProposal(int) bool
		})
		if !ok {
			return false
		}
		if sel.SelectProposal(id) {
			a.selectSurface(i)
			return true
		}
	}
	return false
}

// FreshResults names finished work you have not seen, "" for none (F-194).
func (a *App) FreshResults() string {
	for _, s := range a.surfaces {
		if f, ok := s.(interface{ Fresh() string }); ok {
			return f.Fresh()
		}
	}
	return ""
}

// ShowCrew opens the Workspace on its live crew view (F-189): a click on
// the presence chip, or ctrl+p.
func (a *App) ShowCrew() bool {
	for i, s := range a.surfaces {
		if c, ok := s.(interface{ ShowCrew() bool }); ok && c.ShowCrew() {
			a.selectSurface(i)
			return true
		}
	}
	return false
}

// ShowResults opens the crew on finished work (F-194).
func (a *App) ShowResults() bool {
	for i, s := range a.surfaces {
		if c, ok := s.(interface{ ShowResults() bool }); ok && c.ShowResults() {
			a.selectSurface(i)
			return true
		}
	}
	return false
}

// Visit opens a view on an agent, or on its own when agent is "" (F-208:
// the doors of the office); false when that view cannot take a visitor.
func (a *App) Visit(view, agent string) bool {
	for i, s := range a.surfaces {
		if s.Meta().ID != view {
			continue
		}
		v, ok := s.(interface{ Visit(agent string) bool })
		if !ok || !v.Visit(agent) {
			return false
		}
		a.selectSurface(i)
		return true
	}
	return false
}

// ShowSuggestions switches to Settings → SKILLS on what this project
// could use (F-191); false when no surface has that.
func (a *App) ShowSuggestions() bool {
	for i, s := range a.surfaces {
		if c, ok := s.(interface{ ShowSuggestions() bool }); ok && c.ShowSuggestions() {
			a.selectSurface(i)
			return true
		}
	}
	return false
}

// attentionCount sums the open attention items across surfaces (F-016
// statusline !N segment; recomputed on demand — items resolve out of the
// count the frame their home surface flips them).
func (a *App) attentionCount() int {
	n := 0
	for _, s := range a.surfaces {
		if c, ok := s.(interface{ AttentionCount() int }); ok {
			n += c.AttentionCount()
		}
	}
	return n
}

func (a *App) bodyWidth() int { return a.width }
func (a *App) bodyHeight() int {
	h := a.height - theme.Current.HeightTab - theme.Current.HeightState
	if a.coach != nil {
		h -= coachHeight // the lesson strip sits under the live UI
	}
	if h < 3 {
		h = 3
	}
	return h
}

// View composes tab bar + active surface + optional help overlay + statusline.
func (a *App) View() tea.View {
	// Text with no color of its own takes the theme's, never the
	// terminal's default: dhi-dawn on a dark terminal would otherwise
	// leave plain text light on paper (F-095). The view color covers
	// terminals that honour OSC 10; restyling each line covers the rest.
	lines := strings.Split(a.compose(), "\n")
	base := theme.TextStyle()
	for i, l := range lines {
		lines[i] = kit.Restyle(base, l)
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	v.BackgroundColor = theme.Current.Bg
	v.ForegroundColor = theme.Current.Text
	// Click + wheel events reach the shell as MouseClickMsg/MouseWheelMsg
	// (F-026 P2); the shell routes them to the tab bar and the active
	// surface via narrow seams.
	v.MouseMode = tea.MouseModeCellMotion
	v.ReportFocus = true // a toast while you are elsewhere becomes a desktop notice (F-117)
	if a.selecting {
		// Select mode (F-103): the terminal owns the mouse, so drag
		// selects text and cmd+c / ctrl+shift+c copies it, anywhere.
		v.MouseMode = tea.MouseModeNone
	}
	return v
}

// drainSurfaceCmd returns the work the active surface queued while
// handling input (surfaces.CmdSource): a key or a click may start async
// work, but HandleKey and Click cannot return commands.
func (a *App) drainSurfaceCmd() tea.Cmd {
	var cmd tea.Cmd
	if cs, ok := a.Active().(surfaces.CmdSource); ok {
		cmd = cs.TakeCmd()
	}
	return tea.Batch(cmd, a.takeQueuedGate())
}

// takeQueuedGate starts the gate QueueGate left, if any.
func (a *App) takeQueuedGate() tea.Cmd {
	g := a.queuedGate
	if g == nil {
		return nil
	}
	a.queuedGate = nil
	return a.StartGate(g)
}

// setupPending reports the checklist progress while steps are pending.
func (a *App) setupPending() (done, total int, ok bool) {
	if a.setupItems == nil || a.setupRun == nil {
		return 0, 0, false
	}
	items := a.setupItems()
	for _, it := range items {
		if it.State != kit.ItemPending {
			done++
		}
	}
	return done, len(items), done < len(items)
}

// setupNext opens the first pending step.
func (a *App) setupNext() {
	if a.setupItems == nil || a.setupRun == nil {
		return
	}
	for _, it := range a.setupItems() {
		if it.State == kit.ItemPending {
			a.setupRun(it.ID)
			return
		}
	}
}

// handleClick routes body-local clicks: the help overlay closes on any
// click, row 0 hits the tab bar, else the active surface decides via
// its Click seam (nil-safe — surfaces without mouse behavior ignore it).
func (a *App) handleClick(x, y int) {
	if a.palette != nil {
		a.palette = nil // a click outside dismisses the palette
		return
	}
	if a.showHelp {
		a.showHelp = false
		return
	}
	if y == 0 {
		if i, ok := a.tabs.Hit(x); ok {
			a.goTo(i)
		} else if a.tabs.HitRight(x) {
			a.ShowCrew()
		}
		return
	}
	if y >= a.height-1 { // statusline: its hints act like their keys
		a.clickStatus(x)
		return
	}
	if ch, ok := a.Active().(interface{ Click(x, y int) bool }); ok {
		ch.Click(x, y-1)
	}
}

func (a *App) compose() string {
	a.tabs.Width = a.width
	a.tabs.Right = a.activityChip()
	bar := a.tabs.View()

	a.status = a.buildStatus()
	statusLine := a.status.View()

	// The layout contract (F-054): whatever a surface or gate returns,
	// the body is fitted to exactly the rows between the tab bar and the
	// statusline, so the statusline always sits on the last row and no
	// row overflows the terminal width.
	if a.gateActive() {
		return bar + "\n" + kit.Fit(a.gate.View(), a.width, a.bodyHeight()) + "\n" + statusLine
	}

	body := kit.Fit(a.Active().View(), a.width, a.bodyHeight())
	if a.transLeft > 0 { // fade-in frames (F-012); content unchanged
		body = theme.Faint(body)
	}
	out := bar + "\n" + body + "\n" + statusLine
	if a.coach != nil {
		out = bar + "\n" + body + "\n" + kit.Fit(a.coachView(), a.width, coachHeight) + "\n" + statusLine
	}
	if !a.gateActive() {
		out = a.overlayToast(out)
	}
	if a.quitAsk != nil {
		out = kit.Overlay(strings.Split(out, "\n"), a.quitView(), a.width, a.height)
	} else if a.palette != nil {
		box := a.palette.View(min(70, max(a.width-4, 40)))
		out = kit.Overlay(strings.Split(out, "\n"), box, a.width, a.height)
	} else if a.showHelp {
		// The help dialog overlays the composed view over a dimmed
		// backdrop (F-024) — the surface stays visible beneath it.
		box := a.helpView()
		over := kit.Overlay(strings.Split(out, "\n"), box, a.width, a.height)
		out = over
	}
	return out
}

// Surfaces may expose their active zone + mode for the statusline
// (F-025 Part C). Narrow interface assertions — the Surface contract
// is untouched, and surfaces without them degrade to the neutral base
// line. Since ADR-0040 the keymap lives here too, once: surfaces hand it
// over through surfaces.HintProvider.
type statusContext interface{ StatusContext() (zone, mode string) }

// buildStatus composes the statusline fresh every frame so mode, zone
// and hint changes render live without a surface switch.
func (a *App) buildStatus() *kit.StatusLine {
	sl := kit.DefaultStatusLine(a.Active().Meta().Title)
	// Hints are derived from the live state: the view count follows the
	// registry, and while a surface is taking text the digit/tab/? keys
	// are not offered (they would be typed, not obeyed).
	quit := "^c quit"
	if ct, ok := a.Active().(surfaces.CtrlCTaker); ok && ct.TakesCtrlC() {
		quit = "^q quit" // ctrl+c belongs to the focused terminal
	}
	if a.activeCapturesInput() {
		sl.Globals = []string{"^p palette", quit}
		if t, ok := a.Active().(surfaces.AltDigitTaker); !ok || !t.TakesAltDigits() {
			sl.Globals = []string{"^p palette", kit.AltLabel(fmt.Sprintf("alt+1-%d views", len(a.surfaces))), quit}
		}
		sl.More = ""
	} else {
		sl.Globals = []string{"^p palette", "? help", fmt.Sprintf("1-%d views", len(a.surfaces)), "tab next", quit}
	}
	if a.selecting {
		sl.Left = []kit.StatusSegment{kit.ModeBlock("select")}
		sl.Flash = "drag to select · cmd+c (ctrl+shift+c) copies"
		sl.Hints, sl.Globals, sl.More = []string{"esc done"}, []string{quit}, ""
		sl.Width = a.width
		return sl
	}
	if a.gateActive() {
		// A gate (boot, repair, setup) owns every key: the status row
		// names it and offers only its own keys and quit — view switches
		// and attention would promise what the gate will not do.
		sl.Left = []kit.StatusSegment{kit.ModeBlock("setup")}
		sl.Globals, sl.More = []string{"^c quit"}, ""
		if hp, ok := a.gate.(surfaces.HintProvider); ok {
			sl.Flash, sl.Hints = hp.Hints()
		}
		sl.Width = a.width
		return sl
	}
	if hp, ok := a.Active().(surfaces.HintProvider); ok {
		sl.Flash, sl.Hints = hp.Hints()
	}
	if sc, ok := a.Active().(statusContext); ok {
		zone, mode := sc.StatusContext()
		if mode != "" {
			sl.Left = append(sl.Left, kit.StatusSegment{Text: " "}, kit.ModeChip(mode))
		}
		if zone != "" {
			sl.Left = append(sl.Left, kit.StatusSegment{Text: " " + zone, Style: theme.TextDim()})
		}
	}
	if n := a.attentionCount(); n > 0 {
		sl.Left = append(sl.Left, kit.StatusSegment{Text: " "}, kit.StatusSegment{
			Text:  fmt.Sprintf(" %s %d waiting ", theme.GlyphDiamond, n),
			Style: theme.AttentionPill(),
		})
	}
	// Setup progress (F-098): yields to every hint before it drops, and
	// a click continues with the next step.
	if done, total, ok := a.setupPending(); ok {
		sl.Left = append(sl.Left, kit.StatusSegment{Text: " ", Drop: 1}, kit.StatusSegment{
			Text:  fmt.Sprintf(" setup %d/%d ", done, total),
			Style: theme.Badge(theme.BadgeBusy).Bold(true),
			Drop:  1,
			Key:   "setup",
		})
	}
	sl.Width = a.width
	return sl
}

// clickStatus acts on a click at column x of the status row: a hint does
// what its key does (F-055). A surface hint goes straight to the surface
// — a surface key like "tab" in the git panel must not become the shell's
// view switch — and only shell hints take the global path.
func (a *App) clickStatus(x int) {
	if a.status == nil {
		return
	}
	k, global, ok := a.status.KeyAt(x)
	if !ok {
		return
	}
	if strings.HasPrefix(k, "^") {
		k = "ctrl+" + strings.TrimPrefix(k, "^")
	}
	if !global {
		a.Active().HandleKey(k)
		return
	}
	switch k {
	case "setup":
		a.setupNext()
	case "ctrl+p":
		a.openPalette()
	case "?":
		a.openHelp()
	case "ctrl+c", "ctrl+q":
		// never quit from a stray click
	default:
		a.handleGlobal(k, false)
	}
}

// OpenSettingsSection switches to Settings at the named section ("SETUP",
// F-108); false when there is no such surface or section.
func (a *App) OpenSettingsSection(label string) bool {
	for i, s := range a.surfaces {
		if sel, ok := s.(interface{ GoToSection(string) bool }); ok && sel.GoToSection(label) {
			a.selectSurface(i)
			return true
		}
	}
	return false
}
