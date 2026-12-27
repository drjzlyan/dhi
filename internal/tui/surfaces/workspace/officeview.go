package workspace

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/drjzlyan/dhi/internal/agentkit/live"
	"github.com/drjzlyan/dhi/internal/agentkit/profile"
	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/ideation"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/office"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// The office (F-208) is CREW drawn as a place. It shares CREW's rows,
// selection and keys; this file adds the picture, the card and the doors.

const (
	officeTick = 100 * time.Millisecond
	officeWalk = 50 * time.Millisecond  // somebody walks, or a card moves
	officeCalm = 300 * time.Millisecond // nobody works or walks
	officeCard = 4                      // rows under the room
	officeAsk  = 9                      // rows the card may grow to for a request
)

type officeView struct {
	sim     *office.Office
	list    bool // the list instead, chosen with w
	results bool // the list for this visit only: you came to see results
	away    bool // nobody draws the office: the clock waits for the next frame
	plain   bool // the terminal has too few colours
	busy    bool // somebody works
	ticking bool
	gen     int
	pace    time.Duration // of the tick that is running
	seen    time.Time

	// What the walls show, read once a second.
	at       time.Time
	board    [4]int
	lanes    map[string]int
	next     flowStep
	open     int // reviews not done
	waiting  int
	sessions int
	news     int
	reviews  map[string]bool   // channels of open reviews
	track    map[string]string // each agent's record, in a few words (F-212)
}

type officeTickMsg struct{ gen int }

// officeOn reports whether CREW shows the office at the current size.
func (m *Model) officeOn() bool {
	return m.sec == secCrew && m.trace == nil && m.replay == nil && !m.office.list && !m.office.results && !m.office.plain &&
		m.width >= office.MinCols && m.height >= office.MinRows+officeCard+2 && len(m.officeIDs()) > 0
}

// officeToggle switches between the office and the list. The list opens on
// finished work you have not seen, when there is some.
func (m *Model) officeToggle() {
	m.office.list, m.office.results = !m.office.list && !m.office.results, false
	switch {
	case m.office.list && m.office.news > 0:
		m.live.sel, m.live.drawn = "", ""
	case !m.office.list && !m.officeOn():
		m.inboxHint = m.officeWhyNot()
	}
}

// officeWhyNot says why the list shows although the office was asked for.
func (m *Model) officeWhyNot() string {
	switch {
	case len(m.officeIDs()) == 0:
		return "the office opens with your first agent"
	case m.office.plain:
		return "the office needs a terminal with 256 colours or more"
	}
	return fmt.Sprintf("the office needs a window of about %d×%d", office.MinCols, office.MinRows+officeCard+6)
}

func (m *Model) onColorProfile(p colorprofile.Profile) {
	m.office.plain = p != colorprofile.Unknown && p < colorprofile.ANSI256
}

func (m *Model) officeIDs() []string {
	if m.roster == nil {
		return nil
	}
	return m.roster.AgentIDs()
}

// officeState maps what an agent really does to a place in the office.
func officeState(r crewRow, reviews map[string]bool) office.State {
	switch {
	case r.ask != nil:
		return office.Asking
	case r.turn.ID == 0:
		return office.Ready
	case r.turn.Phase == live.PhaseQueued:
		return office.Queued
	case r.turn.Phase == live.PhaseLearning:
		return office.Learning
	case ideation.IsSessionChannel(r.turn.Channel):
		return office.Meeting
	case reviews[r.turn.Channel], strings.HasPrefix(r.turn.Ask, "/review"):
		return office.Reviewing
	}
	return office.Working
}

// officeWalls reads what the walls show; the stores answer from memory, but
// not ten times a second.
func (m *Model) officeWalls() {
	o := &m.office
	if !o.at.IsZero() && m.now().Sub(o.at) < crewTick {
		return
	}
	o.at, o.board, o.reviews, o.sessions = m.now(), [4]int{}, map[string]bool{}, 0
	o.open = 0
	o.track, o.lanes = map[string]string{}, map[string]int{}
	if m.taskStore != nil {
		cards := m.taskStore.List()
		for _, id := range m.officeIDs() {
			o.track[id] = profile.TrackOf(cards, id).Line()
		}
		for _, tk := range cards {
			for i, st := range tasks.Statuses {
				if tk.Status == st && i < len(o.board) {
					o.board[i]++
					o.lanes[tk.Slug] = i
				}
			}
		}
	}
	if m.reviewSvc != nil {
		for _, r := range m.reviewSvc.Store().List() {
			if !r.Done {
				o.reviews[r.Channel] = true
				o.open++
			}
		}
	}
	if m.sessions != nil {
		o.sessions = len(m.sessions.Sessions())
	}
	m.syncUnread()
	o.waiting = m.countAttention()
	o.next = m.flowNext()
	o.news = 0
	for _, r := range m.finished(m.crewRows(), m.live.since) {
		if r.fresh {
			o.news++
		}
	}
}

// officeRows is one row per agent in desk order, and which one is selected:
// the one you picked, else who needs you, else who works.
func (m *Model) officeRows() (rows []crewRow, cur int) {
	by := map[string]crewRow{}
	for _, r := range m.crewRows() {
		by[r.agent] = r
	}
	cur = -1
	best := crewDone
	for _, id := range m.officeIDs() {
		r := by[id]
		r.agent = id
		if id == m.live.sel {
			cur = len(rows)
		}
		best = min(best, r.state)
		rows = append(rows, r)
	}
	for i := 0; cur < 0 && i < len(rows); i++ {
		if rows[i].state == best {
			cur = i
		}
	}
	return rows, cur
}

func (m *Model) officeScene(rows []crewRow, cur int) office.Scene {
	m.officeWalls()
	o := &m.office
	s := office.Scene{Board: o.board, Lanes: o.lanes, Waiting: o.waiting, Sessions: o.sessions, News: o.news, Hour: m.now().Hour()}
	o.busy = false
	for i, r := range rows {
		a := office.Agent{ID: r.agent, Name: m.agentName(r.agent), State: officeState(r, o.reviews)}
		switch a.State {
		case office.Ready, office.Queued:
		case office.Asking:
			a.Doing = "needs you"
		default:
			a.Doing, o.busy = crewDoing(r.turn), true
		}
		if i == cur {
			s.Selected = r.agent
		}
		s.Agents = append(s.Agents, a)
	}
	return s
}

// agentName is what the agent is called, else its id with a capital.
func (m *Model) agentName(id string) string {
	if a, ok := m.roster.Manifest(id); ok && a.Name != "" {
		return a.Name
	}
	if id == "" {
		return id
	}
	return strings.ToUpper(id[:1]) + id[1:]
}

// ---- clock ----

// officeStart starts the animation when the office came on screen.
func (m *Model) officeStart() tea.Cmd {
	if m.office.ticking || m.office.away || !theme.Motion || m.ws == nil || !m.officeOn() {
		return nil
	}
	m.office.ticking = true
	m.office.gen++
	m.office.seen = m.now()
	return m.officeTickCmd()
}

func (m *Model) officeTickCmd() tea.Cmd {
	gen, every := m.office.gen, officeTick
	switch {
	case m.office.sim != nil && m.office.sim.Moving():
		every = officeWalk
	case !m.office.busy:
		every = officeCalm
	}
	m.office.pace = every
	return tea.Tick(every, func(time.Time) tea.Msg { return officeTickMsg{gen: gen} })
}

func (m *Model) onOfficeTick(msg officeTickMsg) tea.Cmd {
	if msg.gen != m.office.gen {
		return nil
	}
	if !theme.Motion || !m.officeOn() || m.now().Sub(m.office.seen) > time.Second {
		// Another view is on screen although CREW is still this one's section:
		// only a drawn frame may start the clock again.
		m.office.ticking, m.office.away = false, true
		return nil
	}
	if m.office.sim != nil {
		if m.office.pace == officeWalk {
			m.office.sim.StepHalf()
		} else {
			m.office.sim.Step()
		}
	}
	return m.officeTickCmd()
}

// ---- keys ----

// officeOnly drops a finished card selected in the list: the office's card,
// and so its keys, are always about an agent.
func (m *Model) officeOnly() {
	if ids := m.officeIDs(); !slices.Contains(ids, m.live.sel) && !slices.Contains(ids, m.live.drawn) {
		m.live.sel = ""
		rows, cur := m.officeRows()
		m.live.drawn = rows[cur].agent
	} else if !slices.Contains(ids, m.live.sel) {
		m.live.sel = ""
	}
}

// officeKey handles the office's own keys; ok is false for the ones CREW's
// list handles the same way (answer, chat, trace, stop).
func (m *Model) officeKey(key string) (ok bool) {
	m.office.at = time.Time{} // what a key changes shows at once
	rows, cur := m.officeRows()
	if m.live.sel == "" && m.live.drawn != "" { // act on who the last frame showed
		for i, r := range rows {
			if r.agent == m.live.drawn {
				cur = i
			}
		}
	}
	id := rows[cur].agent
	pick := func(i int) {
		if i >= 0 && i < len(rows) {
			m.pickAgent(rows[i].agent)
		}
	}
	floor := func(by int) {
		if s := m.office.sim; s != nil {
			s.SetFloor(s.Floor() + by)
		}
	}
	perRow := 1
	if m.office.sim != nil {
		perRow = m.office.sim.PerRow()
	}
	switch key {
	case "left", "h", "shift+tab":
		pick(cur - 1)
	case "right", "l", "tab":
		pick(cur + 1)
	case "up", "k":
		pick(cur - perRow)
	case "down", "j":
		pick(cur + perRow)
	case "home":
		pick(0)
	case "end", "G":
		pick(len(rows) - 1)
	case "pgdown":
		floor(1)
	case "pgup":
		floor(-1)
	case "t":
		m.openTasksOf(id)
	case "i":
		m.openDoor("ideator", id)
	case "p":
		m.openDoor("editor", id)
	case "b":
		m.enter(office.SpotBoard)
	case "v":
		m.enter(office.SpotReview)
	case "m":
		m.enter(office.SpotLibrary)
	case "u":
		m.enter(office.SpotYou)
	case " ", "space":
		m.flowKey(flowNextKey)
	default:
		return false
	}
	return true
}

func (m *Model) pickAgent(id string) {
	m.live.sel = id
	if m.office.sim != nil {
		m.office.sim.ShowDesk(id)
	}
}

// openTasksOf shows the board with this agent's cards.
func (m *Model) openTasksOf(id string) {
	m.card, m.boardFilter = nil, "@"+id
	m.selectSection(secBoard)
}

// enter opens the feature a place in the office stands for.
func (m *Model) enter(s office.Spot) {
	switch s {
	case office.SpotBoard:
		m.card, m.boardFilter = nil, ""
		m.selectSection(secBoard)
	case office.SpotYou:
		m.selectSection(secInbox)
	case office.SpotReview:
		m.openDoor("reviewer", "")
	case office.SpotMeeting:
		m.openDoor("ideator", "")
	case office.SpotLibrary:
		m.openDoor("settings", "")
	case office.SpotNews:
		m.officeToggle()
	}
}

// openDoor leaves for another view, with an agent when one is meant.
func (m *Model) openDoor(view, agent string) {
	if m.visit == nil || !m.visit(view, agent) {
		m.inboxHint = "the " + view + " could not open here"
	}
}

func (m *Model) officeHints() []string {
	out := []string{"←/→ people", "enter chat", "t tasks", "i ideate", "p pair", "b board", "v reviews", "m memory", "u inbox", "space next step"}
	if rows, cur := m.officeRows(); cur >= 0 {
		if rows[cur].ask != nil {
			out = append([]string{"y yes", "n no", "o once", "a always here"}, out...)
		}
	}
	return append(out, "w list")
}

// ---- drawing ----

// officeBody fills the whole view under the section strip.
func (m *Model) officeBody(w, h int) string {
	m.live.seen, m.office.seen, m.office.away = m.now(), m.now(), false
	if m.office.sim == nil {
		m.office.sim = office.New()
	}
	rows, cur := m.officeRows()
	r := rows[cur]
	m.live.drawn, m.live.shown = r.agent, map[string]int{}
	roomH := h - officeCard
	m.office.sim.Set(m.officeScene(rows, cur), w, roomH)
	if !theme.Motion {
		m.office.sim.Settle()
	}
	lines, zones := m.office.sim.View()
	for _, z := range zones {
		m.hits.Add(z.X, z.Y, z.W, z.H, func(int, int) {
			switch {
			case z.Spot != office.SpotAgent:
				m.enter(z.Spot)
			case m.live.sel == z.Agent:
				m.crewKey("enter")
			default:
				m.pickAgent(z.Agent)
			}
		})
	}
	card, buttons := m.officeCard(r, w)
	top := h - len(card) // a request takes rows from the room, not the reverse
	m.hits.Add(0, top, w, len(card), func(int, int) {})
	for _, b := range buttons {
		key := b.Key
		m.hits.Add(b.From, top+b.Line, b.To-b.From, 1, func(int, int) {
			if !m.flowKey(key) {
				m.crewKey(key)
			}
		})
	}
	return strings.Join(append(lines[:min(top, len(lines))], card...), "\n")
}

// officeCard is the selected agent in words, with what you can do.
func (m *Model) officeCard(r crewRow, w int) ([]string, []kit.ButtonSpan) {
	inner := w - 2
	fill := func(s string) string {
		return kit.PaintRow(" "+kit.ClipEllipsis(s, inner), w, theme.ElevatedBg())
	}
	title := theme.AccentText().Bold(true).Render(m.agentName(r.agent))
	if m.roster != nil {
		if a, ok := m.roster.Manifest(r.agent); ok {
			for _, s := range []string{a.Role, a.Persona} {
				if s != "" {
					title += theme.TextDim().Render(" · " + s)
				}
			}
		}
	}
	var facts []string
	if r.turn.ID != 0 {
		facts = append(facts, elapsed(m.now().Sub(r.turn.Since)), kit.Count(r.turn.Steps, "tool call"))
	}
	if c := m.live.spend.byAgent[r.agent] + r.turn.CostUSD; c > 0 {
		facts = append(facts, usd(c)+" today")
	}
	if t := m.office.track[r.agent]; t != "" && r.turn.ID == 0 {
		facts = append(facts, t)
	}
	if r.queued > 0 && r.turn.Phase != live.PhaseQueued {
		facts = append(facts, fmt.Sprintf("%d queued", r.queued))
	}
	right := theme.TextDim().Render(strings.Join(facts, " · "))
	gap := max(inner-ansi.Width(title)-ansi.Width(right), 1)
	out := []string{fill(title + strings.Repeat(" ", gap) + right)}

	var bs []kit.Button
	if r.ask != nil {
		text := "Asks: " + r.ask.Describe()
		if r.ask.Reason != "" {
			text += " — " + r.ask.Reason
		}
		if r.asks > 1 {
			text += fmt.Sprintf(" (+%d more)", r.asks-1)
		}
		ls := kit.WrapWords(text, inner)
		if len(ls) <= officeAsk-3 {
			for _, l := range ls {
				out = append(out, fill(theme.TextStyle().Render(l)))
			}
			m.live.shown[r.agent] = r.ask.ID // the whole request is on screen: it can be answered
			bs = append(bs, kit.Button{Key: "y", Label: "Yes", Focused: true}, kit.Button{Key: "n", Label: "No", Variant: theme.ButtonDanger},
				kit.Button{Key: "o", Label: "Once", Variant: theme.ButtonSecondary}, kit.Button{Key: "a", Label: "Always here", Variant: theme.ButtonSecondary})
		} else {
			out = append(out, fill(theme.WarningText().Render("Needs your answer. The request is long: press u to read all of it in the inbox.")))
		}
	} else {
		out = append(out, fill(m.officeNow(r)))
	}
	chat := kit.Button{Key: "enter", Label: "Chat", Focused: true}
	if r.ask != nil { // one suggested action at a time: the answer
		chat.Focused, chat.Variant = false, theme.ButtonSecondary
	}
	bs = append(bs, chat,
		kit.Button{Key: "t", Label: "Tasks", Variant: theme.ButtonSecondary},
		kit.Button{Key: "i", Label: "Ideate", Variant: theme.ButtonSecondary},
		kit.Button{Key: "p", Label: "Pair", Variant: theme.ButtonSecondary})
	if r.turn.Task != "" {
		bs = append(bs, kit.Button{Key: "r", Label: "Trace", Variant: theme.ButtonSecondary})
	}
	if r.turn.Stoppable {
		bs = append(bs, kit.Button{Key: "x", Label: "Stop", Variant: theme.ButtonDanger})
	}
	lines, spans := kit.Buttons(bs, inner)
	for i := range spans {
		spans[i].Line += len(out)
		spans[i].From++
		spans[i].To++
	}
	for _, l := range lines {
		out = append(out, fill(l))
	}
	if len(out) == officeCard-1 { // the row to spare shows the way of the work
		line, more := m.flowLine(inner)
		for _, s := range more {
			s.Line, s.From, s.To = len(out), s.From+1, s.To+1
			spans = append(spans, s)
		}
		out = append(out, fill(line))
	}
	for len(out) < officeCard {
		out = append(out, fill(""))
	}
	return out, spans
}

// officeNow says what the agent does, or did last.
func (m *Model) officeNow(r crewRow) string {
	if r.turn.ID == 0 {
		if n := m.openCards(r.agent); n > 0 {
			return theme.TextStyle().Render("Ready. ") + theme.TextDim().Render(kit.Count(n, "open card")+" assigned · "+m.crewLast(r.agent))
		}
		return theme.TextStyle().Render("Ready. ") + theme.TextDim().Render("Nothing assigned: write to "+m.agentName(r.agent)+", or give them a card · "+m.crewLast(r.agent))
	}
	s := theme.InfoText().Render(crewDoing(r.turn))
	if r.turn.Ask != "" {
		s += theme.TextDim().Render(" · asked to: " + r.turn.Ask)
	}
	return s
}

func (m *Model) openCards(agent string) int {
	n := 0
	if m.taskStore != nil {
		for _, tk := range m.taskStore.List() {
			if tk.Assignee == agent && tk.Status != tasks.Done {
				n++
			}
		}
	}
	return n
}
