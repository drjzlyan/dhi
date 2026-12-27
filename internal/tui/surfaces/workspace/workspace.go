// Package workspace is DHI's landing view: the company of agents.
// Four sections — inbox, board, channels, repos — switched with [ ];
// each carries its own cursor and contextual keymap (ADR-0014).
// Management (agents, teams, packs, standards, autopilot cards) lives
// in Settings; this surface keeps the operational floor plus the
// autopilot execution engine (launch catch-up + ticks, ADR-0014 §5).
package workspace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/drjzlyan/dhi/internal/tutorial"

	tea "charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/channelmeta"
	"github.com/drjzlyan/dhi/internal/agentkit/crew"
	"github.com/drjzlyan/dhi/internal/agentkit/episode"
	"github.com/drjzlyan/dhi/internal/agentkit/live"
	"github.com/drjzlyan/dhi/internal/agentkit/org"
	profiface "github.com/drjzlyan/dhi/internal/agentkit/profile"
	"github.com/drjzlyan/dhi/internal/agentkit/skills"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/autopilot"
	"github.com/drjzlyan/dhi/internal/conventions"
	"github.com/drjzlyan/dhi/internal/gitcore"
	"github.com/drjzlyan/dhi/internal/ideation"
	"github.com/drjzlyan/dhi/internal/inbox"
	"github.com/drjzlyan/dhi/internal/review"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/surfaces"
	"github.com/drjzlyan/dhi/internal/unread"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// Timeouts for async operations; the UI stays responsive either way.
const (
	cloneTimeout  = 5 * time.Minute
	taskPRTimeout = 5 * time.Minute
)

// sectionID enumerates the switchable panes (rail order, ADR-0014 §1).
type sectionID uint8

const (
	secCrew sectionID = iota // the office comes first (ADR-0059)
	secInbox
	secBoard
	secChannels
	secRepos
	secCount
)

func (s sectionID) label() string {
	switch s {
	case secInbox:
		return "INBOX"
	case secBoard:
		return "BOARD"
	case secCrew:
		return "CREW"
	case secChannels:
		return "CHANNELS"
	case secRepos:
		return "REPOS"
	default:
		return "CREW"
	}
}

// Model is the Workspace landing surface.
type Model struct {
	crew    crew.Problem // why the roster's agents cannot start (F-185)
	live    crewView     // CREW section (F-189)
	office  officeView   // CREW drawn as a place (F-208)
	hire    func()       // opens the team step
	visit   func(view, agent string) bool
	hits    kit.HitMap         // click zones recorded by the last View (F-055)
	emit    func(event string) // tutorial action events (F-051); nil = not wired
	version string
	ws      *workspace.Workspace
	width   int
	height  int

	sec     sectionID
	cursors [secCount]int
	// offsets is the first visible rendered row per section for panes
	// with a real scroll window (F-025 per-pane scrollbars: INBOX,
	// REPOS). Zero when the section fits.
	offsets [secCount]int

	// Board state (F-021): active lane + per-lane card cursors. Lanes
	// follow tasks.Statuses order (backlog, active, in-review, done).
	boardActive int
	boardCur    [4]int
	// Board depth (F-035): a free-text filter over title/labels/epic/
	// assignee, and a bulk selection set toggled with space.
	boardFilter     string
	boardFilterEdit bool
	boardMarks      map[string]bool

	org    *org.Org
	orgErr string
	pane   *chatPane
	// copyText is text put up for the system clipboard (F-103).
	copyText string
	replay   *runReplay // non-nil = run-replay pane open (F-014)

	form formState

	taskStore *tasks.Store
	roster    profiface.Roster
	reviewSvc *review.Service

	autopilots *autopilot.Store // nil = store unavailable (not a workspace)
	bus        *bus.Bus
	rt         turnHandler
	now        func() time.Time
	armSeq     uint64 // autopilot tick-chain guard: exactly one in flight
	cancelAuto func()

	approvals    *tools.Approvals                                             // pending-approval queue (F-016 source)
	unreadStore  *unread.Store                                                // read-mark store (F-017); nil = no bus
	worktreeHint string                                                       // where an attached worktree lands ("" = default text)
	unreadErr    string                                                       // store unavailable: named, never silent
	chatMetaErr  string                                                       // reactions/edits/pins store unavailable
	unreadCounts map[string]int                                               // per-frame rail counts (syncUnread)
	openChat     func() bool                                                  // focus editor chat approvals (F-016 jump)
	openReview   func(id string) bool                                         // reviewer select (F-016 jump)
	openEditor   func(paths []string) bool                                    // editor open-in-editor (repos `e`, F-026 P3)
	working      func(channel string, thread int64) bool                      // live turn indicator (F-035 Part D)
	agentWorking func(id string) bool                                         // agent presence (F-072/F-073)
	card         *cardPage                                                    // open card page (F-073)
	trace        *tracePane                                                   // open task trace (F-074)
	assign       *assignPicker                                                // assignee picker (F-073)
	branchForFn  func(slug string) string                                     // conventional task branch (F-073/F-075)
	commitPrefix func(slug string) string                                     // commit subject start (F-075)
	writeCommit  func(ctx context.Context, slug, text string) (string, error) // AI markers → message (F-182)
	openWorktree func(label, dir string) bool                                 // editor: worktree as a tree root (F-073)
	// takeAfterAttach is the card whose attach form came from T: once
	// attached, its worktree opens in the editor.
	takeAfterAttach string
	episodes        *episode.Store            // assignee plan / verify / spend (F-067)
	sessions        *ideation.Store           // pending proposals → inbox (F-033)
	openIdeator     func(proposalID int) bool // ideator jump (F-033 inbox)
	inboxHint       string                    // last jump degrade hint (visible, never silent)
	lastStatus      map[string]tasks.Status   // card statuses at the last look (ship toast, F-093)
	toast           *kit.Toast                // raised, not yet taken by the shell
	inboxPreviewOn  bool                      // last inbox frame docked the preview (decision buttons shown)
	snoozeTarget    inbox.Item                // item parked by the fSnooze form
	secrets         SecretSaver               // F-089: where a typed secret goes
	secretAsk       *tools.Approval           // the request the fSecret form answers
	secretChoice    string                    // the Decide choice it was answered with
	snoozeChain     bool                      // expiry tick chain in flight (F-017)

	chromeSeen string    // last chrome flash content (toast dedupe, F-026 P7)
	chromeAt   time.Time // when that content first appeared

	events       chan wsEvent
	cancelSub    func()
	cancelOrg    func()
	cancelUnread func()
}

var _ surfaces.Surface = (*Model)(nil)

type wsEvent struct {
	kind     uint8 // evPing | evCloneDone | evTaskPRDone
	err      string
	packName string // task slug for evTaskPRDone
	prNum    int
	flash    string
}

const (
	evPing uint8 = iota
	evCloneDone
	evTaskPRDone
	evPingFlash  // ping with flash message
	evAttachDone // a worktree attached off the UI (its branch named by an agent, F-182)
)

// errString converts error to string, empty string if nil.
func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Deps carries the services this surface operates. Zero fields degrade
// their sections to visible "unavailable" rows rather than errors.
type Deps struct {
	// WorktreeHint says where an attached worktree lands, shown in the attach
	// form ("" = the in-workspace default). F-053.
	WorktreeHint string
	Bus          *bus.Bus
	Runtime      turnHandler
	CrewProblem  crew.Problem // why Runtime is nil although agents exist (F-185)
	Tasks        *tasks.Store
	Roster       profiface.Roster
	ReviewSvc    *review.Service           // nil = task PR creation unavailable
	Approvals    *tools.Approvals          // nil = no pending-approval inbox source
	Secrets      SecretSaver               // stores a secret an agent asked for (F-089); nil = can't
	Unread       *unread.Store             // shared read-mark store (F-017); opened here if nil
	Autopilots   *autopilot.Store          // shared with Settings (F-023); opened here if nil
	OpenChat     func() bool               // focus editor chat (approval jump)
	OpenReview   func(id string) bool      // reviewer select (in_review jump)
	OpenEditor   func(paths []string) bool // editor open-in-editor (repos `e`)
	// Working reports an in-flight agent turn for a thread (F-035
	// Part D); nil renders no live indicator.
	Working func(channel string, thread int64) bool
	// Crew is the live view of the turns in flight (F-189); nil = no runtime.
	Crew live.Watcher
	// AgentWorking reports whether an agent has any turn in flight: the
	// rail's presence dot and the board's "working" chip (F-072/F-073).
	AgentWorking func(id string) bool
	// BranchFor expands the conventions' task-branch template for a card
	// (F-073); nil falls back to task/<slug>.
	BranchFor func(slug string) string
	// CommitPrefix is the start of a commit subject for a card from the
	// conventions' subject template, up to its first AI part ("PROJ-12: ");
	// "" = none (F-075). {ai:…} markers typed into the form are written on
	// commit (F-182).
	CommitPrefix func(slug string) string
	// WriteCommit turns the commit text the human submitted into the
	// message: AI markers written, the body format added (F-182). It may
	// take a minute; the board runs it off the UI. nil = text as typed.
	WriteCommit func(ctx context.Context, slug, text string) (string, error)
	// OpenWorktree shows a task worktree as an editor tree root and
	// switches to the editor (F-073 take-it flow).
	OpenWorktree func(label, dir string) bool
	// Sessions is the ideation store: pending agent proposals surface in
	// the inbox (F-033). nil = no proposal rows.
	Sessions *ideation.Store
	// OpenIdeator jumps the Ideator surface to a proposal (F-033 inbox
	// jump). Returns false when unknown/unavailable.
	OpenIdeator func(proposalID int) bool
	// Visit opens another view from the office (F-208), with an agent when
	// one is meant: "ideator", "reviewer", "settings" or "editor" (pair).
	Visit func(view, agent string) bool
	// PickTeam opens the setup step that hires the first agents.
	PickTeam func()
	// Episodes is the agents' working state (F-066/F-067): the board's
	// card pane shows the assignee's plan, DHI's verify verdict and the
	// episode's spend. nil = no episode block.
	Episodes *episode.Store
	// MemoryLimits are the live prompt and session token budgets
	// (memory.prompt_tokens / memory.session_tokens) the chat's context
	// meter measures against (F-127); nil shows sizes without a limit.
	MemoryLimits func() (prompt, session int)
}

// New returns the workspace model. A nil ws renders the not-a-workspace
// empty state (all keys inert).
// SetEmitter implements surfaces.Emitter: the shell learns what the user
// just did so a running tutorial can advance on the real action (F-051).
func (m *Model) SetEmitter(fn func(event string)) { m.emit = fn }

// act reports one user action (UI goroutine only).
func (m *Model) act(event string) {
	if m.emit != nil {
		m.emit(event)
	}
}

func New(version string, ws *workspace.Workspace, d Deps) *Model {
	m := &Model{
		version:      version,
		ws:           ws,
		events:       make(chan wsEvent, 16),
		worktreeHint: d.WorktreeHint,
		sec:          secCrew,
	}
	if ws != nil {
		if o, err := org.Load(ws.Root); err == nil {
			m.org = o
		} else {
			m.orgErr = err.Error()
		}
		m.taskStore = d.Tasks
		m.roster = d.Roster
		m.reviewSvc = d.ReviewSvc
		m.bus = d.Bus
		m.rt = d.Runtime
		m.crew = d.CrewProblem
		m.live.watch = d.Crew
		m.visit, m.hire = d.Visit, d.PickTeam
		m.now = time.Now
		m.approvals = d.Approvals
		m.secrets = d.Secrets
		m.openChat = d.OpenChat
		m.openReview = d.OpenReview
		m.openEditor = d.OpenEditor
		m.working = d.Working
		m.agentWorking = d.AgentWorking
		m.branchForFn = d.BranchFor
		m.commitPrefix = d.CommitPrefix
		m.writeCommit = d.WriteCommit
		m.openWorktree = d.OpenWorktree
		m.episodes = d.Episodes
		m.sessions = d.Sessions
		m.openIdeator = d.OpenIdeator
		switch {
		case d.Autopilots != nil:
			m.autopilots = d.Autopilots // shared with Settings (F-023)
		default:
			if as, err := autopilot.Open(ws); err == nil {
				m.autopilots = as
			}
		}
		if d.Bus != nil {
			m.pane = newChatPane(d.Bus, d.Runtime, m.org)
			m.pane.profile = m.agentProfileLines
			m.pane.agentWorking = d.AgentWorking
			m.pane.crew = d.CrewProblem
			m.pane.meter = &chatMeter{episodes: d.Episodes, limits: d.MemoryLimits}
			m.pane.approvals = d.Approvals
			m.pane.decide = m.decideAsk
			if cm, err := channelmeta.Open(ws.Root); err != nil {
				m.chatMetaErr = err.Error()
			} else {
				m.pane.meta = cm
			}
			m.wireUnreadSeams()
			switch {
			case d.Unread != nil:
				m.unreadStore = d.Unread // shared with the editor chat
			default:
				if us, err := unread.Open(ws, d.Bus); err != nil {
					m.unreadErr = err.Error()
				} else {
					m.unreadStore = us
				}
			}
		}
	}
	return m
}

func (m *Model) Meta() surfaces.Meta { return surfaces.Meta{ID: "workspace", Title: "Workspace"} }

// StatusContext feeds the app statusline (F-025): the active zone plus
// a mode chip when a modal or the replay pane owns the keys.
func (m *Model) StatusContext() (string, string) {
	zone := strings.ToLower(m.sec.label())
	switch {
	case m.replay != nil:
		return zone, "REPLAY"
	case m.form.kind != fNone:
		return zone, "FORM"
	}
	return zone, ""
}

// Commands implements surfaces.CommandProvider (F-041): a jump to every
// section, plus the board's most-used actions while it is showing.
func (m *Model) Commands() []surfaces.Command {
	var out []surfaces.Command
	for s := sectionID(0); s < secCount; s++ {
		s := s
		out = append(out, surfaces.Command{Group: "Workspace", Title: "Go to " + s.label(), Hint: "[ ]", Run: func() tea.Cmd {
			m.replay = nil
			m.sec = s
			return nil
		}})
	}
	if m.sec == secChannels && m.pane != nil {
		// G-X3: user-invocable skills; running one fills the composer.
		list := m.pane.skillList()
		for _, k := range skills.Commands(list) {
			k := k
			out = append(out, surfaces.Command{Group: "Skill", Title: "/" + k.Slug + " — " + k.Description, Hint: "composer", Run: func() tea.Cmd {
				m.pane.input.SetValue("/" + k.Slug + " ")
				m.pane.focus = true
				return nil
			}})
		}
		if n := skills.ShadowNote(list); n != "" {
			out = append(out, surfaces.Command{Group: "Skill", Title: n, Run: func() tea.Cmd { return nil }})
		}
	}
	if m.sec == secBoard && m.taskStore != nil {
		out = append(out,
			surfaces.Command{Group: "Board", Title: "New task", Hint: "n", Run: func() tea.Cmd { m.HandleKey("n"); return nil }},
			surfaces.Command{Group: "Board", Title: "Filter cards", Hint: "/", Run: func() tea.Cmd { m.HandleKey("/"); return nil }},
		)
	}
	return out
}

// CapturesInput implements surfaces.InputCapturer: a modal form, the
// board filter and the channel composer/search/reaction picker all take
// plain keys (digits, "?", tab) as text.
func (m *Model) CapturesInput() bool {
	if m.form.kind != fNone || m.boardFilterEdit || m.assign != nil || (m.trace != nil && m.trace.searching) {
		return true
	}
	return m.sec == secChannels && m.pane != nil && m.pane.capturing()
}

// Init starts the change pumps for re-render triggers and arms the
// autopilot chain — launch catch-up rides the due-now tick (F-015),
// execution stays on this surface (ADR-0014 §5).
func (m *Model) Init() tea.Cmd {
	if m.ws == nil {
		return nil
	}
	ch, cancel := m.ws.Subscribe()
	m.cancelSub = cancel
	go func() {
		for range ch {
			m.send(wsEvent{kind: evPing})
		}
	}()
	if m.org != nil {
		och, ocancel := m.org.Subscribe()
		m.cancelOrg = ocancel
		go func() {
			for range och {
				m.send(wsEvent{kind: evPing})
			}
		}()
	}
	cmds := []tea.Cmd{m.listen(), m.readCrewSeen()}
	if m.pane != nil {
		m.refreshPaneRail()
		m.pane.resubscribe()
		cmds = append(cmds, m.listenPane())
	}
	if m.autopilots != nil {
		ach, acancel := m.autopilots.Subscribe()
		m.cancelAuto = acancel
		go func() {
			for range ach {
				m.send(wsEvent{kind: evPing})
			}
		}()
		cmds = append(cmds, m.launchAutopilots())
	}
	if m.unreadStore != nil {
		uch, ucancel := m.unreadStore.Subscribe()
		m.cancelUnread = ucancel
		go func() {
			for range uch {
				m.send(wsEvent{kind: evPing})
			}
		}()
		cmds = append(cmds, m.armSnoozeTick())
	}
	return tea.Batch(cmds...)
}

// launchAutopilots runs what came due while DHI was closed, once, and
// then follows the schedules. Only a launch does: a daily time that has
// passed otherwise means tomorrow, and a card that cannot run must not be
// tried in a loop.
func (m *Model) launchAutopilots() tea.Cmd {
	if len(m.autopilots.Due(m.now())) == 0 {
		return m.armAutopilots()
	}
	m.autoArmed()
	return func() tea.Msg { return autopilotTickMsg{} }
}

// armAutopilots runs the F-015 re-evaluation chain: an explicit tick to
// the next schedule/date boundary, or an immediate catch-up when a card
// is due right now. Paused/absent stores arm nothing (no tick chain).
// The guard (armSeq) keeps exactly one chain in flight per surface.
func (m *Model) armAutopilots() tea.Cmd {
	if m.autopilots == nil {
		return nil
	}
	if !m.autoArmed() {
		return nil
	}
	next, ok := m.autopilots.NextArm(m.now())
	if !ok {
		m.autoDisarm()
		return nil
	}
	d := time.Until(next)
	if d < 0 {
		d = 0
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return autopilotTickMsg{} })
}

func (m *Model) autoArmed() bool {
	if m.armSeq > 0 {
		return false
	}
	m.armSeq++
	return true
}

func (m *Model) autoDisarm() { m.armSeq = 0 }

// autopilotTickMsg fires when an armed tick boundary arrives.
type autopilotTickMsg struct{}

// onAutopilotTick runs the launch/in-session catch-up and re-arms the
// chain for the next boundary.
func (m *Model) onAutopilotTick() tea.Cmd {
	m.autoDisarm()
	if m.autopilots != nil {
		m.catchUpAutopilots()
	}
	return m.armAutopilots()
}

// refreshPaneRail rebuilds channel sources from live org+roster state.
func (m *Model) refreshPaneRail() {
	if m.pane == nil {
		return
	}
	var teams []org.Team
	if m.org != nil {
		teams = m.org.Teams()
	}
	agents := []string{}
	if roster, err := org.LoadRoster(m.ws); err == nil {
		for _, a := range roster {
			agents = append(agents, a.ID)
		}
	}
	m.pane.buildChannels(agents, teams)
}

type paneMsg struct{}

func (m *Model) listenPane() tea.Cmd {
	ch := m.pane.events
	return func() tea.Msg {
		_, ok := <-ch
		if !ok {
			return nil
		}
		return paneMsg{}
	}
}

func (m *Model) send(ev wsEvent) {
	select {
	case m.events <- ev:
	default:
	}
}

func (m *Model) listen() tea.Cmd {
	ch := m.events
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return ev
	}
}

func (m *Model) Resize(w, h int) { m.width, m.height = w, h }

// Update handles async events: pings re-render; clone results resolve
// the busy modal or surface the error inline.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case paneMsg:
		return m.listenPane()
	case wsEvent:
		if msg.kind == evPing && m.pane != nil {
			m.refreshPaneRail()
		}
		switch msg.kind {
		case evCloneDone:
			if m.form.kind == fAdd && m.form.busy {
				m.form.busy = false
				if msg.err != "" {
					m.form.err = msg.err
				} else {
					m.form = formState{}
				}
			}
		case evTaskPRDone:
			if msg.err != "" {
				m.flashErr(msg.err)
			} else {
				m.form = formState{flash: "PR #" + itoa(msg.prNum) +
					" created for " + msg.packName}
			}
		case evPingFlash:
			if msg.err != "" {
				m.flashErr(msg.err) // a failed commit or push says so
			} else {
				m.form = formState{flash: msg.flash}
			}
		case evAttachDone:
			switch {
			case msg.err != "":
				m.flashErr("worktree: " + msg.err)
			case m.takeAfterAttach == msg.packName:
				m.takeAfterAttach = ""
				m.openTakenWorktree(msg.packName)
			default:
				m.form = formState{flash: "worktree ready for " + msg.packName}
			}
		}
		if msg.kind == evPing && m.autopilots != nil {
			// A card changed (created/armed/removed): the schedule set
			// moved — re-arm the tick chain for the new boundaries so a
			// brand-new interval card starts ticking without a resize.
			m.autoDisarm()
			return tea.Batch(m.armAutopilots(), m.listen())
		}
		return m.listen()
	case autopilotTickMsg:
		return m.onAutopilotTick()
	case tea.ColorProfileMsg:
		m.onColorProfile(msg.Profile)
		return nil
	case officeTickMsg:
		return m.onOfficeTick(msg)
	case crewTickMsg:
		return m.onCrewTick(msg)
	case crewSeenMsg:
		m.live.since, m.live.seenTo = msg.at, msg.at
		return nil
	case crewSpendMsg:
		m.live.spend, m.live.spendAt, m.live.loading = msg, m.now(), false
		return nil
	case snoozeTickMsg:
		return m.onSnoozeTick()
	}
	return nil
}

// ---- forms ----

// modalKind enumerates overlay states.
type modalKind uint8

const (
	fNone modalKind = iota
	fAdd
	fRename
	fRemoveConfirm
	fTaskNew
	fTaskAssign
	fTaskAttach
	fTaskThread
	fTaskRemoveConfirm
	fTaskPR
	fTaskCommit
	fTaskPush
	fTaskMove
	fTaskLabels
	fTaskPriority
	fTaskEpic
	fTaskDue
	fTaskBulkMove
	fSnooze
	fTaskComment
	fSecret
)

// SecretSaver stores a secret for the workspace at root ("" = every
// workspace): credstore.Store (F-089).
type SecretSaver interface {
	SetIn(root, name, value string) error
}

// field is the canonical kit field: in-value cursor (left/right),
// paste, shift+tab, focus-visible rendering ride kit.Form (F-026 P3a).
type field = kit.Field

func textField(label, value string) field {
	return kit.NewTextField(label, value)
}

// toggleField is a cycling single-choice field (F-017 snooze presets).
func toggleField(label string, opts []string) field {
	return kit.NewToggleField(label, opts, 0)
}

// toggleFieldAt opens the choice at a specific index (lane picker).
func toggleFieldAt(label string, opts []string, initial int) field {
	return kit.NewToggleField(label, opts, initial)
}

// formState is the active modal (zero kind = none). Inputs live in the
// canonical kit.Form; orig captures the entity being edited so renames
// of the name buffer cannot detach the target. err stays local (tests
// assert it) and mirrors into the kit form for rendering.
type formState struct {
	kind  modalKind
	ownID bool // new task: the id was typed, so it stops following the title
	orig  string
	f     *kit.Form
	busy  bool
	err   string
	flash string
}

func (fs *formState) fields() []field {
	if fs.f == nil {
		return nil
	}
	return fs.f.Fields
}

func (fs *formState) values() []string {
	if fs.f == nil {
		return nil
	}
	return fs.f.Values()
}

func (fs *formState) curField() int {
	if fs.f == nil {
		return 0
	}
	return fs.f.Cur()
}

func (fs *formState) target() string { return fs.orig }

// openForm opens kind with the orig target and canonical kit fields
// (confirm modals pass no fields).
func openForm(kind modalKind, orig string, fields ...field) formState {
	f := formState{kind: kind, orig: orig}
	f.f = kit.NewForm("", fields...)
	return f
}

// ---- key routing ----

func (m *Model) HandleKey(key string) bool {
	if m.ws == nil {
		return false
	}
	if m.form.kind != fNone {
		return m.formKey(key)
	}
	return m.sectionKey(key)
}

// Wheel routes wheel events to the focused section (F-026 P2): three
// rows per tick through the same key path as j/k; forms and the
// channels composer never see the wheel.
func (m *Model) Wheel(dy int) bool {
	if dy == 0 || m.ws == nil || m.form.kind != fNone ||
		(m.pane != nil && m.pane.focus) {
		return false
	}
	key := "k"
	if dy > 0 {
		key = "j"
	}
	scrolled := false
	for i := 0; i < 3; i++ {
		if m.HandleKey(key) {
			scrolled = true
		}
	}
	return scrolled
}

// HelpSections feeds the shell's contextual help (F-026 P7): the
// active section's live keymap — the same wording as its chrome bar.
func (m *Model) HelpSections() [][2]string {
	hints := m.sectionHints()
	out := make([][2]string, 0, len(hints)+2)
	out = append(out, [2]string{"[ / ]", "switch sections"})
	out = append(out, [2]string{"j / k", "move the cursor"})
	out = append(out, kit.HintRows(hints...)...)
	return kit.DedupeHelpRows(out)
}

func (m *Model) sectionKey(key string) bool {
	// Run-replay pane (F-014/F-026): modal until esc, or a section
	// switch which CLOSES it first (a hidden replay must not keep
	// owning keys while the board renders beneath it).
	typing := m.CapturesInput() // brackets are text there, as in a[0]
	if m.trace != nil {
		if typing || (key != "[" && key != "]") {
			return m.traceKey(key)
		}
		m.trace = nil // a section switch closes the trace first
	}
	if m.replay != nil {
		switch key {
		case "esc":
			m.replay = nil
			return true
		case "[":
			m.replay = nil
			m.sec = (m.sec - 1 + secCount) % secCount
			return true
		case "]":
			m.replay = nil
			m.sec = (m.sec + 1) % secCount
			return true
		}
		return m.replay.Key(key, m)
	}

	switch {
	case typing:
	case key == "[":
		m.sec = (m.sec - 1 + secCount) % secCount
		return true
	case key == "]":
		m.sec = (m.sec + 1) % secCount
		return true
	}

	switch m.sec {
	case secInbox:
		return m.inboxKey(key)
	case secBoard:
		if m.assign != nil {
			return m.assignPickerKey(key)
		}
		if m.card != nil {
			return m.cardPageKey(key)
		}
		return m.boardKey(key)
	case secCrew:
		return m.crewKey(key)
	case secChannels:
		return m.pane != nil && m.pane.handleKey(key)
	case secRepos:
		return m.reposKey(key)
	}
	return false
}

func clampCursor(c *int, n int) {
	if *c >= n {
		*c = maxInt(n-1, 0)
	}
	if *c < 0 {
		*c = 0
	}
}

func (m *Model) flashErr(msg string) {
	m.form = formState{kind: fNone, err: msg}
}

// ---- REPOS section (member repos) ----

func (m *Model) reposKey(key string) bool {
	members := m.ws.Members()
	c := &m.cursors[secRepos]
	clampCursor(c, len(members))
	switch key {
	case "j", "down":
		if *c < len(members)-1 {
			*c++
		}
		return true
	case "k", "up":
		if *c > 0 {
			*c--
		}
		return true
	case "a", "n":
		m.form = openForm(fAdd, "",
			textField("name ", ""), textField("path ", ""))
		return true
	case "r", "enter":
		if len(members) > 0 {
			mem := members[*c]
			m.form = openForm(fRename, mem.Name, textField("new  ", mem.Name))
		}
		return true
	case "d", "delete":
		if len(members) > 0 {
			m.form = openForm(fRemoveConfirm, members[*c].Name)
		}
		return true
	case "e":
		if len(members) > 0 && m.openEditor != nil {
			mem := members[*c]
			if !m.openEditor([]string{mem.Path}) {
				m.inboxHint = "editor unavailable — open " + mem.Name + " by hand"
			}
			return true
		}
	}
	return false
}

// ---- BOARD section (F-021): the kanban over the task store ----

// boardGroups snapshots the store into the four lanes, in
// tasks.Statuses order. Pure over List(); rendering and keys share it.
func (m *Model) boardGroups() [4][]tasks.Task {
	var g [4][]tasks.Task
	if m.taskStore == nil {
		return g
	}
	ix := map[tasks.Status]int{}
	for i, s := range tasks.Statuses {
		ix[s] = i
	}
	for _, tk := range m.taskRows() {
		if i, ok := ix[tk.Status]; ok {
			g[i] = append(g[i], tk)
		}
	}
	return g
}

// boardSelected returns the card under the cursor.
func (m *Model) boardSelected(g [4][]tasks.Task) (tasks.Task, bool) {
	if m.boardActive < 0 || m.boardActive >= 4 {
		return tasks.Task{}, false
	}
	col := g[m.boardActive]
	if len(col) == 0 {
		return tasks.Task{}, false
	}
	cur := m.boardCur[m.boardActive]
	if cur < 0 || cur >= len(col) {
		return col[len(col)-1], true
	}
	return col[cur], true
}

func (m *Model) boardKey(key string) bool {
	if m.boardFilterEdit {
		switch key {
		case "esc":
			m.boardFilterEdit = false
			m.boardFilter = ""
		case "enter":
			m.boardFilterEdit = false
		default:
			m.boardFilter, _ = kit.EditQuery(m.boardFilter, key)
		}
		return true
	}
	g := m.boardGroups()
	switch key {
	case "h", "left":
		if m.boardActive > 0 {
			m.boardActive--
		}
		return true
	case "l", "right":
		if m.boardActive < 3 {
			m.boardActive++
		}
		return true
	case "j", "down":
		if len(g[m.boardActive]) > 0 &&
			m.boardCur[m.boardActive] < len(g[m.boardActive])-1 {
			m.boardCur[m.boardActive]++
		}
		return true
	case "k", "up":
		if m.boardCur[m.boardActive] > 0 {
			m.boardCur[m.boardActive]--
		}
		return true
	case "g":
		m.boardCur[m.boardActive] = 0
		return true
	case "G":
		if n := len(g[m.boardActive]); n > 0 {
			m.boardCur[m.boardActive] = n - 1
		}
		return true
	case "/", "f":
		m.boardFilterEdit = true
		return true
	case "C":
		m.clearBoardMarks()
		return true
	}

	tk, ok := m.boardSelected(g)
	if !ok {
		// The board is inert without a selected card, but `n` always
		// works and the board swallows navigation keys above.
		if key == "n" && m.taskStore != nil {
			m.form = m.newTaskForm()
			return true
		}
		return false
	}

	switch key {
	case "n":
		if m.taskStore == nil {
			return false
		}
		m.form = m.newTaskForm()
	case "s":
		if m.taskStore != nil {
			slug := tk.Slug
			next := nextStatus(tk.Status)
			if err := m.taskStore.SetStatus(slug, next); err != nil {
				m.flashErr(err.Error())
				return true
			}
			// Focus follows the card into its new lane (the board is a
			// kanban, not a list — selection never strands in the old
			// column).
			m.followCardIntoLane(slug)
		}
	case "S":
		if m.taskStore != nil {
			if err := m.taskStore.SetStatus(tk.Slug, prevStatus(tk.Status)); err != nil {
				m.flashErr(err.Error())
				return true
			}
			m.followCardIntoLane(tk.Slug)
		}
	case "m":
		if m.taskStore != nil {
			m.form = openForm(fTaskMove, tk.Slug,
				toggleFieldAt("lane ", statusLabels(), statusIndex(tk.Status)))
		}
	case "a":
		m.openAssignPicker(tk)
	case "T":
		m.takeCard(tk)
	case "enter":
		m.openCardPage(tk)
	case "w":
		m.form = openForm(fTaskAttach, tk.Slug,
			textField("member ", ""),
			textField("branch ", m.branchFor(tk.Slug)))
	case "t":
		m.form = openForm(fTaskThread, tk.Slug,
			textField("channel ", tk.ThreadChannel),
			textField("thread# ", itoa(int(tk.ThreadID))))
	case "x", "d":
		m.form = openForm(fTaskRemoveConfirm, tk.Slug)
	case "p":
		switch {
		case m.reviewSvc == nil:
			m.flashErr("review service unavailable — cannot create PRs")
		case len(tk.ChangeSets) == 0:
			m.flashErr("card has no worktree — attach one first (w)")
		default:
			m.form = openForm(fTaskPR, tk.Slug,
				textField("title ", tk.Title),
				textField("base  ", "main"))
		}
	case "c":
		if m.taskStore == nil || len(tk.ChangeSets) == 0 {
			m.flashErr("card has no worktree — attach one first (w)")
			return true
		}
		prefix := ""
		if m.commitPrefix != nil {
			prefix = m.commitPrefix(tk.Slug)
		}
		m.form = openForm(fTaskCommit, tk.Slug, textField("message ", prefix))
	case "u":
		if m.taskStore == nil || len(tk.ChangeSets) == 0 {
			m.flashErr("card has no worktree — attach one first (w)")
			return true
		}
		m.form = openForm(fTaskPush, tk.Slug)
	case "r":
		if len(tk.Runs) == 0 && tk.ThreadChannel == "" {
			m.flashErr("card has no runs or thread to trace yet")
			return true
		}
		m.openTrace(tk, "")
	case "o":
		return m.boardOpenOnFloor(tk)
	case "N":
		if m.taskStore == nil {
			return false
		}
		m.form = openForm(fTaskComment, tk.Slug, textField("comment ", ""))
	case "L":
		m.form = openForm(fTaskLabels, tk.Slug, textField("labels ", strings.Join(tk.Labels, ",")))
	case "P":
		m.form = openForm(fTaskPriority, tk.Slug,
			toggleFieldAt("priority ", priorityLabels(), priorityIndex(tk.Priority)))
	case "E":
		m.form = openForm(fTaskEpic, tk.Slug, textField("epic   ", tk.Epic))
	case "D":
		m.form = openForm(fTaskDue, tk.Slug, textField("due    ", tk.Due))
	case " ":
		m.toggleBoardMark(tk.Slug)
	case "M":
		if len(m.boardMarks) == 0 {
			m.flashErr("no cards marked — space marks a card")
			return true
		}
		m.form = openForm(fTaskBulkMove, "",
			toggleFieldAt("lane ", statusLabels(), statusIndex(tk.Status)))
	default:
		return false
	}
	return true
}

// toggleBoardMark adds/removes a card from the bulk selection.
func (m *Model) toggleBoardMark(slug string) {
	if m.boardMarks == nil {
		m.boardMarks = map[string]bool{}
	}
	if m.boardMarks[slug] {
		delete(m.boardMarks, slug)
	} else {
		m.boardMarks[slug] = true
	}
}

func (m *Model) clearBoardMarks() {
	m.boardMarks = map[string]bool{}
}

// priorityLabels is the priority picker's option order.
func priorityLabels() []string {
	out := make([]string, 0, len(tasks.Priorities)+1)
	out = append(out, "(unset)")
	for _, p := range tasks.Priorities {
		out = append(out, string(p))
	}
	return out
}

// priorityIndex maps a priority to its picker index (0 = unset).
func priorityIndex(p tasks.Priority) int {
	if p == "" {
		return 0
	}
	for i, v := range tasks.Priorities {
		if v == p {
			return i + 1
		}
	}
	return 0
}

// priorityWord returns the picker value at an index.
func priorityWord(i int) tasks.Priority {
	if i <= 0 || i > len(tasks.Priorities) {
		return ""
	}
	return tasks.Priorities[i-1]
}

// boardOpenOnFloor is the board→floor jump (F-021): the bound thread,
// else the assignee's DM; neither → a named flash, never a guess.
func (m *Model) boardOpenOnFloor(tk tasks.Task) bool {
	if tk.ThreadChannel != "" && m.pane != nil {
		if m.pane.openAt(tk.ThreadChannel, tk.ThreadID, 0) {
			m.sec = secChannels
			return true
		}
	}
	if tk.Assignee != "" && tk.Assignee != "you" && m.pane != nil {
		if m.pane.openAt("dm:"+tk.Assignee, 0, 0) {
			m.sec = secChannels
			return true
		}
	}
	m.flashErr("no bound thread or agent assignee to open")
	return true
}

func nextStatus(st tasks.Status) tasks.Status {
	for i, s := range tasks.Statuses {
		if s == st {
			return tasks.Statuses[(i+1)%len(tasks.Statuses)]
		}
	}
	return tasks.Backlog
}

// prevStatus is the backward kanban move (`S`, F-026 P3).
func prevStatus(st tasks.Status) tasks.Status {
	for i, s := range tasks.Statuses {
		if s == st {
			return tasks.Statuses[(i-1+len(tasks.Statuses))%len(tasks.Statuses)]
		}
	}
	return tasks.Backlog
}

// statusLabels is the lane-picker field order (tasks.Statuses).
// splitCSV splits a comma-separated form value into trimmed entries.
func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// indexOfValue returns the position of v in opts (-1 when absent).
func indexOfValue(opts []string, v string) int {
	for i, o := range opts {
		if o == v {
			return i
		}
	}
	return -1
}

func statusLabels() []string {
	out := make([]string, 0, len(tasks.Statuses))
	for _, s := range tasks.Statuses {
		out = append(out, string(s))
	}
	return out
}

func statusIndex(st tasks.Status) int {
	for i, s := range tasks.Statuses {
		if s == st {
			return i
		}
	}
	return 0
}

// followCardIntoLane puts the board cursor on the card's lane and row.
func (m *Model) followCardIntoLane(slug string) {
	for li, col := range m.boardGroups() {
		for ci, t2 := range col {
			if t2.Slug == slug {
				m.boardActive = li
				m.boardCur[li] = ci
				return
			}
		}
	}
}

// taskRows lists every card in store order.
func (m *Model) taskRows() []tasks.Task {
	if m.taskStore == nil {
		return nil
	}
	all := m.taskStore.List()
	if strings.TrimSpace(m.boardFilter) == "" {
		return all
	}
	out := make([]tasks.Task, 0, len(all))
	for _, tk := range all {
		if boardMatches(tk, m.boardFilter) {
			out = append(out, tk)
		}
	}
	return out
}

// boardMatches reports whether a card matches the free-text board filter
// (F-035): a case-insensitive substring over title, slug, assignee, epic
// and labels; "@name" is that assignee only.
func boardMatches(tk tasks.Task, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	if who, ok := strings.CutPrefix(q, "@"); ok { // exactly this assignee (F-208)
		return strings.ToLower(tk.Assignee) == who
	}
	hay := strings.ToLower(strings.Join(append([]string{
		tk.Title, tk.Slug, tk.Assignee, tk.Epic,
	}, tk.Labels...), " "))
	return strings.Contains(hay, q)
}

// ---- autopilot execution (ADR-0014 §5) ----
// (catchUpAutopilots/autopilotRun/rostered live in autopilots.go)

// ---- form keys & submission ----

func (m *Model) formKey(key string) bool {
	f := &m.form
	f.f.Busy = f.busy // kit focus-trap mirrors the async state
	if f.busy {
		return true // swallow while async work runs
	}
	switch f.kind {
	case fRemoveConfirm, fTaskRemoveConfirm:
		switch key {
		case "enter":
			m.submitConfirm()
			return true
		case "esc", "n":
			m.closeForm()
			return true
		}
		return true // confirm modals swallow everything else
	}

	switch key {
	case "esc":
		m.closeForm()
		return true
	case "enter":
		m.submitForm()
		return true
	}
	if f.kind == fTaskNew {
		m.newTaskKey(key)
		return true
	}
	f.f.HandleKey(key) // tab/shift+tab/backspace/left/right/runes/paste
	return true        // the modal swallows everything else (focus trap)
}

func (m *Model) closeForm() {
	flash := m.form.flash
	m.form = formState{flash: flash}
}

func (m *Model) submitForm() {
	f := &m.form
	switch f.kind {
	case fAdd:
		name := strings.TrimSpace(f.values()[0])
		loc := strings.TrimSpace(f.values()[1])
		if err := workspace.ValidateName(name); err != nil {
			f.err = err.Error()
			return
		}
		if loc == "" {
			f.err = "path or URL required"
			return
		}
		if isCloneSource(loc) {
			dst := filepath.Join(m.ws.Root, name)
			if _, err := os.Stat(dst); err == nil {
				f.err = dst + " already exists"
				return
			}
			f.busy = true
			f.err = ""
			go m.cloneAndRegister(name, loc, dst)
			return
		}
		if err := m.ws.AddMember(name, loc); err != nil {
			f.err = err.Error()
			return
		}
		m.closeForm()
	case fRename:
		newName := strings.TrimSpace(f.values()[0])
		if newName == f.target() {
			m.closeForm()
			return
		}
		if err := m.ws.RenameMember(f.target(), newName); err != nil {
			f.err = err.Error()
			return
		}
		m.closeForm()
	case fTaskNew:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		title := strings.TrimSpace(f.values()[ntTitle])
		if title == "" {
			f.err = "give the task a title"
			return
		}
		slug := strings.TrimSpace(f.values()[ntID])
		if slug == "" {
			slug = m.taskStore.FreeSlug(title)
		}
		assignee, team := f.choice(ntAssign), f.choice(ntTeam)
		if err := m.taskStore.Create(slug, title, assignee, team); err != nil {
			f.err = err.Error()
			return
		}
		m.closeForm()
		m.act(tutorial.EvTaskCreated)
		if tk, ok := m.taskStore.Get(slug); ok {
			m.handoff(tk)
		}
	case fTaskAssign:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		if err := m.taskStore.Assign(f.orig, strings.TrimSpace(f.values()[0])); err != nil {
			f.err = err.Error()
			return
		}
		m.closeForm()
		if tk, ok := m.taskStore.Get(f.orig); ok {
			m.handoff(tk)
		}
	case fTaskAttach:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		member := strings.TrimSpace(f.values()[0])
		branch := strings.TrimSpace(f.values()[1])
		// The worktree checkout (and an agent writing the branch name's AI
		// parts, F-182) runs off the UI; evAttachDone opens it if taking.
		slug := f.orig // closeForm resets the form f points at
		m.closeForm()
		m.attachAsync(slug, member, branch)
	case fTaskThread:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		channel := strings.TrimSpace(f.values()[0])
		tid := int64(0)
		_, _ = fmt.Sscanf(strings.TrimSpace(f.values()[1]), "%d", &tid)
		if err := m.taskStore.BindThread(f.orig, channel, tid); err != nil {
			f.err = err.Error()
			return
		}
		m.closeForm()
	case fTaskPR:
		title := strings.TrimSpace(f.values()[0])
		base := strings.TrimSpace(f.values()[1])
		if title == "" || base == "" {
			f.err = "title and base required"
			return
		}
		slug := f.orig
		tk, ok := m.taskStore.Get(slug)
		if !ok || len(tk.ChangeSets) == 0 {
			f.err = "card lost its worktree"
			return
		}
		m.closeForm()
		m.form = formState{kind: fNone, flash: "creating PR…"}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), taskPRTimeout)
			defer cancel()
			// One PR per member branch, as pr_open does (F-032); the
			// conventions' PR title and body apply in the review service.
			ev := wsEvent{kind: evTaskPRDone, packName: slug}
			var failures []string
			for i, cs := range tk.ChangeSets {
				meta, err := m.reviewSvc.CreatePRForBranch(ctx, cs.Member, cs.Branch, title, base)
				if err != nil {
					failures = append(failures, cs.Member+": "+err.Error())
					continue
				}
				if i == 0 || ev.prNum == 0 {
					ev.prNum = meta.Number
					if serr := m.taskStore.SetPR(slug, meta.Number, meta.URL); serr != nil {
						failures = append(failures, "PR #"+itoa(meta.Number)+" created, but the card could not record it: "+serr.Error())
					}
				}
			}
			if len(failures) > 0 {
				ev.err = strings.Join(failures, "; ")
			}
			m.send(ev)
		}()
		return
	case fTaskCommit:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		message := strings.TrimSpace(f.values()[0])
		if message == "" {
			f.err = "commit message required"
			return
		}
		slug := f.orig
		tk, ok := m.taskStore.Get(slug)
		if !ok || len(tk.ChangeSets) == 0 {
			f.err = "card has no worktree"
			return
		}
		m.closeForm()
		m.form = formState{kind: fNone, flash: "committing..."}
		if len(conventions.Markers(message)) > 0 {
			m.form.flash = "writing the AI parts of the message, then committing…"
		}
		write := m.writeCommit
		go func() {
			var err error
			if write != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				message, err = write(ctx, slug, message)
				cancel()
			}
			if err == nil {
				err = m.taskStore.Commit(slug, message)
			}
			ev := wsEvent{kind: evPingFlash, err: errString(err)}
			if err == nil {
				ev.flash = "committed"
			}
			m.send(ev)
		}()
		return
	case fTaskPush:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		slug := f.orig
		m.closeForm()
		m.form = formState{kind: fNone, flash: "pushing..."}
		go func() {
			err := m.taskStore.PushBranch(slug)
			ev := wsEvent{kind: evPingFlash, err: errString(err)}
			if err == nil {
				ev.flash = "pushed"
			}
			m.send(ev)
		}()
		return
	case fTaskMove:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		next := tasks.Status(f.values()[0])
		if err := m.taskStore.SetStatus(f.orig, next); err != nil {
			f.err = err.Error()
			return
		}
		m.followCardIntoLane(f.orig)
		m.closeForm()
	case fTaskLabels:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		if err := m.taskStore.SetLabels(f.orig, splitCSV(f.values()[0])); err != nil {
			f.err = err.Error()
			return
		}
		m.closeForm()
	case fTaskPriority:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		if err := m.taskStore.SetPriority(f.orig, priorityWord(indexOfValue(priorityLabels(), f.values()[0]))); err != nil {
			f.err = err.Error()
			return
		}
		m.closeForm()
	case fTaskEpic:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		if err := m.taskStore.SetEpic(f.orig, f.values()[0]); err != nil {
			f.err = err.Error()
			return
		}
		m.closeForm()
	case fTaskComment:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		if err := m.taskStore.AddComment(f.orig, bus.Human, f.values()[0]); err != nil {
			f.err = err.Error()
			return
		}
		m.closeForm()
	case fTaskDue:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		if err := m.taskStore.SetDue(f.orig, f.values()[0]); err != nil {
			f.err = err.Error()
			return
		}
		m.closeForm()
	case fTaskBulkMove:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		next := tasks.Status(f.values()[0])
		slugs := make([]string, 0, len(m.boardMarks))
		for slug := range m.boardMarks {
			slugs = append(slugs, slug)
		}
		sort.Strings(slugs)
		m.closeForm()
		for _, slug := range slugs {
			if err := m.taskStore.SetStatus(slug, next); err != nil {
				m.flashErr(err.Error())
				return
			}
		}
		m.clearBoardMarks()
		m.form = formState{kind: fNone, flash: "moved " + kit.Count(len(slugs), "card") + " to " + string(next)}
	case fSecret:
		m.submitSecret()
	case fSnooze:
		if m.snoozeTarget.Kind != inbox.AgentMessage {
			f.err = "snooze target lost — reopen with z"
			return
		}
		m.snoozeSelected(m.snoozeTarget, f.values()[0])
		m.closeForm()
	}
}

func (m *Model) submitConfirm() {
	f := &m.form
	switch f.kind {
	case fRemoveConfirm:
		if err := m.ws.RemoveMember(f.target()); err != nil {
			f.err = err.Error()
			return
		}
		c := &m.cursors[secRepos]
		clampCursor(c, len(m.ws.Members()))
		m.closeForm()
	case fTaskRemoveConfirm:
		if m.taskStore == nil {
			f.err = "task store unavailable"
			return
		}
		if err := m.taskStore.Remove(f.target()); err != nil {
			f.err = err.Error()
			return
		}
		rows := m.taskRows()
		clampCursor(&m.boardCur[m.boardActive], len(m.boardGroups()[m.boardActive]))
		_ = rows
		m.closeForm()
	}
}

// async workers ----

func (m *Model) cloneAndRegister(name, url, dst string) {
	ctx, cancel := context.WithTimeout(context.Background(), cloneTimeout)
	defer cancel()
	if _, err := gitcore.Clone(ctx, url, dst); err != nil {
		_ = os.RemoveAll(dst)
		m.send(wsEvent{kind: evCloneDone, err: err.Error()})
		return
	}
	if err := m.ws.AddMember(name, dst); err != nil {
		m.send(wsEvent{kind: evCloneDone, err: err.Error()})
		return
	}
	m.send(wsEvent{kind: evCloneDone})
}

func isCloneSource(loc string) bool {
	for _, p := range []string{"http://", "https://", "git://", "ssh://", "git@"} {
		if strings.HasPrefix(loc, p) {
			return true
		}
	}
	return false
}

// handoff posts a task's brief as the human and dispatches it (F-036),
// so creating or assigning a card actually starts the work: the bound
// thread when the card has one, else the team channel (a bare post
// reaches the team lead), else the assignee's DM. A card with neither
// an assignee nor a team has no one to hand to and posts nothing.
func (m *Model) handoff(tk tasks.Task) { m.handoffFrom(tk, "") }

// handoffFrom is handoff for a card that changed hands: the brief names
// the previous owner and the worktree the work lives in (F-073).
func (m *Model) handoffFrom(tk tasks.Task, prev string) {
	if m.bus == nil || tk.Assignee == bus.Human || (tk.Assignee == "" && tk.Team == "") {
		return
	}
	ch, thread := "dm:"+tk.Assignee, int64(0)
	// A thread in someone else's DM would route the brief to them: a
	// card that changed hands starts over in the new owner's DM (F-073).
	ownThread := tk.ThreadChannel != "" &&
		(!bus.IsDM(tk.ThreadChannel) || tk.ThreadChannel == "dm:"+tk.Assignee)
	switch {
	case ownThread:
		ch, thread = tk.ThreadChannel, tk.ThreadID
	case tk.Team != "" && (tk.ThreadChannel == "" || tk.Assignee == ""):
		ch = "#" + tk.Team // a bare team post reaches the team lead
	}
	text := fmt.Sprintf("task %s: %s", tk.Slug, tk.Title)
	if brief := continuationBrief(tk, prev); brief != "" {
		text += "." + brief
	}
	if tk.Assignee != "" && !strings.HasPrefix(ch, "dm:") {
		text = "@" + tk.Assignee + " " + text
	}
	posted, err := m.bus.Post(bus.Message{Channel: ch, Thread: thread, Author: bus.Human, Text: text})
	if err != nil {
		m.flashErr("hand-off failed: " + err.Error())
		return
	}
	// F-067: the brief becomes the card's thread, so the agent's turn is
	// card-bound — the card context, run records, worktree and verify
	// loop all hang off that binding. Unbound, an assigned card ran as a
	// plain chat turn.
	if !ownThread && m.taskStore != nil {
		if err := m.taskStore.BindThread(tk.Slug, posted.Channel, posted.ID); err != nil {
			m.flashErr("hand-off: could not bind the card to its thread: " + err.Error())
		}
	}
	if m.rt != nil {
		m.rt.Handle(context.Background(), posted)
	} else if m.crew.Any() { // F-185: never a hand-off nobody hears
		m.flashErr("handed over, but " + m.crew.Line())
	}
}

// wsRoot is the workspace root, "" without a workspace.
func (m *Model) wsRoot() string {
	if m.ws == nil {
		return ""
	}
	return m.ws.Root
}

// OpenNewTask shows the board with the new-task dialog open (the Editor
// start page's "New task", F-097); false without a task store.
func (m *Model) OpenNewTask() bool {
	if m.taskStore == nil {
		return false
	}
	m.sec = secBoard
	m.form = m.newTaskForm()
	return true
}

// TakeCopy implements surfaces.Copier: a message or trace put up for the
// system clipboard, handed over once.
func (m *Model) TakeCopy() (string, bool) {
	text := m.copyText
	if m.pane != nil && m.pane.copyText != "" {
		text, m.pane.copyText = m.pane.copyText, ""
	}
	m.copyText = ""
	return text, text != ""
}
