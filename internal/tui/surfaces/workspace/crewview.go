package workspace

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/agentkit/budget"
	"github.com/drjzlyan/dhi/internal/agentkit/live"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// CREW (F-189): every agent on one screen, the ones that need you first.
// It polls the runtime's in-memory snapshot once a second, and only while
// it is on screen.

const (
	crewTick       = time.Second
	crewSpendEvery = 10 * time.Second // the ledger is a file; read it seldom, off the UI
	crewWide       = 104              // section width that docks the detail pane
)

type crewView struct {
	watch   live.Watcher
	sel     string         // the agent you moved to ("" = top row): rows re-sort while you look
	drawn   string         // the agent the last frame showed selected; keys act on it
	shown   map[string]int // agent → the approval id its row showed last
	seen    time.Time      // last time the section was drawn
	ticking bool
	gen     int
	frame   int
	spend   crewSpendMsg
	spendAt time.Time
	loading bool      // a ledger read is in flight
	first   int       // first row drawn
	since   time.Time // F-194: results after this are new; fixed while CREW is open
	seenTo  time.Time // newest result seen, as saved
}

type crewTickMsg struct{ gen int }

// crewSpendMsg is what the ledger says about today, and each agent's last run.
type crewSpendMsg struct {
	today   float64
	runs    int
	byAgent map[string]float64
	last    map[string]budget.Entry
}

type crewState uint8 // sort order: what needs you comes first

const (
	crewAsking crewState = iota
	crewWorking
	crewIdle
	crewDone // F-194: a finished card, listed under the agents
)

type crewRow struct {
	agent  string // the agent, or a finished card's key
	done   *receipt
	state  crewState
	turn   live.Turn // zero when idle
	queued int
	ask    *tools.Approval
	asks   int
}

// crewRows builds one row per agent, asking first, then working, then idle.
func (m *Model) crewRows() []crewRow {
	var ids []string
	if m.roster != nil {
		ids = append(ids, m.roster.AgentIDs()...)
	}
	rows := map[string]*crewRow{}
	add := func(id string) *crewRow {
		if rows[id] == nil {
			rows[id] = &crewRow{agent: id, state: crewIdle}
		}
		return rows[id]
	}
	for _, id := range ids {
		add(id)
	}
	if m.live.watch != nil {
		for _, t := range m.live.watch.Live() {
			r := add(t.Agent)
			if t.Phase == live.PhaseQueued {
				r.queued++
				if r.turn.ID == 0 {
					r.turn = t
				}
				continue
			}
			r.turn, r.state = t, crewWorking
		}
	}
	if m.approvals != nil {
		for _, ap := range m.approvals.List() { // oldest first
			r := add(ap.Agent)
			if r.ask == nil {
				r.ask, r.state = ap, crewAsking
			}
			r.asks++
		}
	}
	out := make([]crewRow, 0, len(rows))
	for _, r := range rows {
		if r.queued > 0 && r.state == crewIdle {
			r.state = crewWorking
		}
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].state != out[j].state {
			return out[i].state < out[j].state
		}
		return out[i].agent < out[j].agent
	})
	return out
}

// crewList is the agents, then their finished work.
func (m *Model) crewList() []crewRow {
	rows := m.crewRows()
	for _, r := range m.finished(rows, m.live.since) {
		rows = append(rows, crewRow{agent: r.key(), state: crewDone, done: &r})
	}
	return rows
}

func (m *Model) crewBusy() int {
	n := 0
	for _, r := range m.crewRows() {
		if r.state != crewIdle {
			n++
		}
	}
	return n
}

// crewCursor finds the selected agent's row. Until you move, the cursor
// rests on the top row when it needs you, else on the first new result.
func (m *Model) crewCursor(rows []crewRow) int {
	if m.live.sel == "" && len(rows) > 0 && rows[0].state != crewAsking {
		for i, r := range rows {
			if r.done != nil && r.done.fresh {
				return i
			}
		}
	}
	return crewIndex(rows, m.live.sel)
}

func crewIndex(rows []crewRow, agent string) int {
	for i, r := range rows {
		if r.agent == agent {
			return i
		}
	}
	return 0
}

// ShowCrew opens the section (the tab bar's "agents working" chip).
func (m *Model) ShowCrew() bool {
	if m.ws == nil || m.modalOpen() {
		return false
	}
	m.trace, m.replay, m.sec, m.live.sel = nil, nil, secCrew, ""
	m.office.results = false
	m.leaveBoard()
	return true
}

// Home is the view's first screen: its key pressed again leads here.
func (m *Model) Home() { m.ShowCrew() }

// ShowResults opens CREW on what got done (F-194: the start page's line),
// in the list, which shows it in full. Your choice of view stays.
func (m *Model) ShowResults() bool {
	if !m.ShowCrew() {
		return false
	}
	m.office.results = true
	return true
}

// TakeCmd implements surfaces.CmdSource: whatever key, click or view
// switch brought CREW on screen, its refresh starts here.
func (m *Model) TakeCmd() tea.Cmd { return tea.Batch(m.crewStart(), m.officeStart()) }

func (m *Model) crewStart() tea.Cmd {
	if m.sec != secCrew || m.live.ticking || m.ws == nil {
		return nil
	}
	m.live.ticking = true
	m.live.gen++
	m.live.seen = m.now()
	if m.live.seenTo.After(m.live.since) {
		m.live.since = m.live.seenTo // a new visit: what the last one showed is no longer new
	}
	return tea.Batch(m.crewTickCmd(), m.crewSpendCmd(), m.markCrewSeen())
}

func (m *Model) crewTickCmd() tea.Cmd {
	gen := m.live.gen
	return tea.Tick(crewTick, func(time.Time) tea.Msg { return crewTickMsg{gen: gen} })
}

// onCrewTick keeps the refresh going while CREW is drawn; another view on
// screen (no draw for two ticks) ends it, and TakeCmd starts it again.
func (m *Model) onCrewTick(msg crewTickMsg) tea.Cmd {
	if msg.gen != m.live.gen {
		return nil
	}
	if m.sec != secCrew || m.now().Sub(m.live.seen) > 3*crewTick {
		m.live.ticking, m.office.results = false, false
		return nil
	}
	m.live.frame++
	return tea.Batch(m.crewTickCmd(), m.crewSpendCmd(), m.markCrewSeen())
}

func (m *Model) crewSpendCmd() tea.Cmd {
	if m.live.loading || (!m.live.spendAt.IsZero() && m.now().Sub(m.live.spendAt) < crewSpendEvery) {
		return nil
	}
	m.live.loading = true
	root, now := m.ws.Root, m.now()
	return func() tea.Msg {
		es, _ := budget.Open(root).Entries() // unreadable: the turn itself reports it
		return foldSpend(es, now)
	}
}

func foldSpend(es []budget.Entry, now time.Time) crewSpendMsg {
	out := crewSpendMsg{byAgent: map[string]float64{}, last: map[string]budget.Entry{}}
	day := budget.DayStart(now)
	for _, e := range es {
		if e.Kind == "" && !e.At.Before(out.last[e.Agent].At) {
			out.last[e.Agent] = e
		}
		if e.At.Before(day) {
			continue
		}
		out.today += e.CostUSD
		out.byAgent[e.Agent] += e.CostUSD
		if e.Kind == "" {
			out.runs++
		}
	}
	return out
}

// ---- keys ----

func (m *Model) crewKey(key string) bool {
	if key == "w" {
		m.officeToggle()
		return true
	}
	if m.officeOn() {
		if m.officeOnly(); m.officeKey(key) {
			return true
		}
	}
	rows := m.crewList()
	c := m.crewCursor(rows)
	if m.live.sel == "" && m.live.drawn != "" {
		c = crewIndex(rows, m.live.drawn) // the top row may have changed since the last frame
	}
	move := func(i int) bool {
		if i >= 0 && i < len(rows) {
			m.live.sel = rows[i].agent
		}
		return true
	}
	switch key {
	case "j", "down":
		return move(c + 1)
	case "k", "up":
		return move(c - 1)
	case "home":
		return move(0)
	case "G", "end":
		return move(len(rows) - 1)
	}
	if len(rows) == 0 {
		if key == "enter" && m.hire != nil && !m.crew.Any() {
			m.hire()
			return true
		}
		return false
	}
	r := rows[c]
	if r.done != nil {
		return m.receiptKey(r.done, key)
	}
	if choice, ok := tools.DecideKeys[key]; ok && r.ask != nil {
		// Answer the request you read, not one that took its place since.
		if m.live.shown[r.agent] != r.ask.ID {
			m.inboxHint = r.agent + " has a new request: read it, then answer"
			return true
		}
		m.inboxHint = m.decideAsk(r.ask, choice)
		return true
	}
	switch key {
	case "enter":
		m.openCrewChat(r)
	case "r":
		tk, ok := m.taskByslug(r.turn.Task)
		if !ok {
			m.inboxHint = r.agent + " is not on a card, so there is no trace; enter opens the conversation"
			return true
		}
		m.openTrace(tk, "")
	case "x":
		switch {
		case r.turn.ID == 0:
			m.inboxHint = r.agent + " is not working"
		case r.turn.Phase == live.PhaseLearning:
			m.inboxHint = r.agent + " has already replied; it is recording what it learned"
		case m.live.watch.StopTurn(r.turn.ID):
			m.inboxHint = "stopped " + r.agent
		default:
			m.inboxHint = r.agent + "'s turn has not started or just ended"
		}
	default:
		return false
	}
	return true
}

func (m *Model) openCrewChat(r crewRow) {
	ch, root, msg := "dm:"+r.agent, int64(0), int64(0)
	if r.turn.ID != 0 {
		ch, msg = r.turn.Channel, r.turn.Trigger
		if r.turn.Thread != r.turn.Trigger { // a top-level message is its own thread root
			root = r.turn.Thread
		}
	}
	if m.pane == nil || !m.pane.openAt(ch, root, msg) {
		m.inboxHint = ch + " is not available in CHANNELS"
		return
	}
	m.sec = secChannels
}

func (m *Model) crewHints() []string {
	if m.officeOn() {
		return m.officeHints()
	}
	rows := m.crewList()
	if len(rows) == 0 {
		return nil
	}
	r := rows[m.crewCursor(rows)]
	if r.done != nil {
		return m.receiptHints(r.done)
	}
	var out []string
	if r.ask != nil {
		out = append(out, "y yes", "n no", "o once", "a always here")
	}
	out = append(out, "enter conversation", "w office")
	if r.turn.Task != "" {
		out = append(out, "r trace")
	}
	if r.turn.Stoppable {
		out = append(out, "x stop")
	}
	return out
}

// ---- drawing ----

func (m *Model) crewBody(w, h int) string {
	m.live.seen = m.now()
	rows := m.crewList()
	if len(rows) == 0 {
		e := kit.EmptyState{Glyph: theme.GlyphSpark, Title: "Your office is empty",
			Why:    "Hire your first agents and they sit here: who is on what, for how long, at what cost, and who waits for you.",
			Action: "enter picks a team"}
		if m.crew.Any() {
			e.Title, e.Why, e.Action = "Your agents can't start", m.crew.Why, m.crew.Fix
		}
		m.hits.Add(0, 0, w, h, func(int, int) { m.crewKey("enter") })
		return strings.Join(e.Lines(w, h), "\n")
	}
	cur := m.crewCursor(rows)
	m.live.drawn = rows[cur].agent
	out := []string{m.crewSummary(rows, w), ""}
	listW, sideW := w, 0
	if w >= crewWide {
		sideW = clampInt(w*2/5, 40, 64)
		listW = w - sideW - 1
	}

	m.live.shown = map[string]int{}
	bodyH := h - len(out)
	var groups [][]string
	for i, r := range rows {
		if r.done == nil {
			groups = append(groups, m.crewRowLines(r, listW, i == cur))
			continue
		}
		g := []string{m.receiptLine(r.done, listW, i == cur)}
		if i == 0 || rows[i-1].done == nil {
			g = append([]string{"", theme.SectionHeader().Render("FINISHED")}, g...)
		}
		groups = append(groups, g)
	}
	// Window by row group, keeping the selected one whole.
	first := clampInt(m.live.first, 0, len(rows)-1)
	if cur < first {
		first = cur
	}
	height := func(from, to int) (n int) {
		for _, g := range groups[from : to+1] {
			n += len(g)
		}
		return n
	}
	for first < cur && height(first, cur) > bodyH {
		first++
	}
	m.live.first = first
	var left []string
	for i := first; i < len(rows) && len(left)+len(groups[i]) <= bodyH; i++ {
		id := rows[i].agent
		m.hits.Add(0, len(out)+len(left), listW, len(groups[i]), func(int, int) {
			if m.live.sel == id {
				m.crewKey("enter")
				return
			}
			m.live.sel = id
		})
		left = append(left, groups[i]...)
		if rows[i].ask != nil {
			m.live.shown[id] = rows[i].ask.ID
		}
	}
	if sideW > 0 {
		left = sideBySide(left, m.crewSide(rows[cur], sideW-3, bodyH), listW, sideW, bodyH)
	}
	return strings.Join(append(out, left...), "\n")
}

// crewSummary is the one-line answer to "how is it going?".
func (m *Model) crewSummary(rows []crewRow, w int) string {
	var ask, busy, fresh int
	running := 0.0
	for _, r := range rows {
		if r.done != nil && r.done.fresh {
			fresh++
		}
		switch r.state {
		case crewAsking:
			ask++
		case crewWorking:
			busy++
		}
		running += r.turn.CostUSD
	}
	var parts []string
	if ask > 0 {
		parts = append(parts, theme.Pill(theme.Current.Warning).Bold(true).Render(fmt.Sprintf(" %s %d waiting on you ", theme.GlyphDiamond, ask)))
	}
	if busy > 0 {
		parts = append(parts, theme.Badge(theme.BadgeBusy).Render(fmt.Sprintf(" %s %d working ", m.crewSpin(), busy)))
	}
	if fresh > 0 {
		parts = append(parts, theme.Badge(theme.BadgeInfo).Render(" "+kit.Count(fresh, "new result")+" "))
	}
	if ask+busy+fresh == 0 {
		parts = append(parts, theme.TextDim().Render("everyone is free — write to anyone, or assign a card"))
	}
	if m.live.spend.runs > 0 || running > 0 {
		parts = append(parts, theme.TextDim().Render(fmt.Sprintf("today %s · %s", kit.Count(m.live.spend.runs, "run"), usd(m.live.spend.today+running))))
	}
	return kit.ClipEllipsis(strings.Join(parts, "  "), w)
}

func (m *Model) crewSpin() string {
	if !theme.Motion {
		return theme.GlyphBusy
	}
	return kit.SpinnerGlyph(m.live.frame)
}

// crewRowLines draws one agent: a line, plus the request when it waits.
func (m *Model) crewRowLines(r crewRow, w int, selected bool) []string {
	mark := "  "
	name := theme.TextStyle()
	if selected {
		mark, name = theme.TabActive().Render(theme.GlyphCursor)+" ", theme.TabActive()
	}
	var glyph, what, clock, right string
	switch r.state {
	case crewAsking:
		glyph = theme.WarningText().Render(theme.GlyphDiamond)
		what = theme.WarningText().Render("needs your answer")
	case crewWorking:
		glyph = theme.InfoText().Render(m.crewSpin())
		what = theme.TextStyle().Render(crewDoing(r.turn))
	default:
		glyph = theme.TextMuted().Render(theme.GlyphTodo)
		what = theme.TextMuted().Render(m.crewLast(r.agent))
	}
	if r.turn.ID != 0 {
		clock = elapsed(m.now().Sub(r.turn.Since))
		if w >= 60 {
			cost := ""
			if r.turn.CostUSD > 0 {
				cost = usd(r.turn.CostUSD)
			}
			right = theme.AccentText().Render(kit.Sparkline(r.turn.Pulse[:])) + theme.TextDim().Render(fmt.Sprintf(" %7s", cost))
		}
		right += theme.TextStyle().Render(fmt.Sprintf(" %6s", clock))
	}
	nameW := clampInt(w/6, 10, 16)
	left := mark + glyph + " " + name.Render(padTo(kit.ClipEllipsis(r.agent, nameW), nameW)) + " "
	if r.turn.Task != "" && w >= 80 {
		left += theme.AccentText().Render(padTo(kit.ClipEllipsis(r.turn.Task, 18), 18)) + " "
	}
	mid := maxInt(w-ansi.Width(left)-ansi.Width(right)-1, 4)
	queued := ""
	if r.queued > 0 && r.turn.Phase != live.PhaseQueued {
		queued = theme.TextMuted().Render(fmt.Sprintf(" +%d queued", r.queued))
	}
	what = kit.ClipEllipsis(what, maxInt(mid-ansi.Width(queued), 4)) + queued // the step gives way, not the count
	line := left + padTo(kit.ClipEllipsis(what, mid), mid) + " " + right
	lines := []string{line}
	if r.ask != nil {
		more := ""
		if r.asks > 1 {
			more = fmt.Sprintf("  (+%d more)", r.asks-1)
		}
		text := "wants " + r.ask.Describe() + more
		if r.ask.Reason != "" {
			text += " — " + r.ask.Reason
		}
		for _, l := range kit.WrapWords(text, maxInt(w-6, 12)) {
			lines = append(lines, "    "+theme.TextDim().Render(l))
		}
	}
	for i := range lines {
		lines[i] = kit.ClipEllipsis(lines[i], w)
		if selected {
			lines[i] = kit.PaintRow(lines[i], w, theme.SelectionBg())
		}
	}
	return lines
}

// crewDoing names the turn's current step, or its phase when it has none.
func crewDoing(t live.Turn) string {
	switch t.Phase {
	case live.PhaseQueued:
		return "queued"
	case live.PhaseLearning:
		return "replied · recording what it learned"
	case live.PhaseCompacting:
		return "summarising the conversation"
	}
	if t.Step != "" {
		return t.Step
	}
	if t.Phase == live.PhasePlanning {
		return "planning"
	}
	return "starting"
}

func (m *Model) crewLast(agent string) string {
	e, ok := m.live.spend.last[agent]
	if !ok {
		return "free"
	}
	s := "free · last run"
	if e.Task != "" {
		s = "free · last on " + e.Task
	}
	if at := timeAgo(e.At, m.now()); at != "now" {
		return s + " " + at + " ago"
	}
	return s + " just now"
}

func (m *Model) crewSide(r crewRow, w, h int) []string {
	if r.done != nil {
		return m.receiptDetail(r.done, w, h)
	}
	return m.crewDetail(r, w, h)
}

// crewDetail is the selected agent in full: the request with its answers,
// what was asked of it, and the trail of what it just did.
func (m *Model) crewDetail(r crewRow, w, h int) []string {
	title := r.agent
	if m.roster != nil {
		if a, ok := m.roster.Manifest(r.agent); ok && a.Role != "" {
			title += theme.TextMuted().Render("  " + a.Role)
		}
	}
	out := []string{theme.AccentText().Render(title), ""}
	head := func(s string) { out = append(out, theme.SectionHeader().Render(s)) }
	wrap := func(s string) {
		for _, l := range kit.WrapWords(s, w) {
			out = append(out, theme.TextStyle().Render(l))
		}
	}
	if r.ask != nil {
		head("NEEDS YOU")
		wrap(r.ask.Describe())
		if r.ask.Reason != "" {
			for _, l := range kit.WrapWords(r.ask.Reason, w) {
				out = append(out, theme.TextDim().Render(l))
			}
		}
		out = append(out, approvalConsequences(w)...)
		out = append(out, "")
	}
	if r.turn.ID == 0 {
		out = append(out, theme.TextDim().Render(m.crewLast(r.agent)))
		if c := m.live.spend.byAgent[r.agent]; c > 0 {
			out = append(out, theme.TextDim().Render(usd(c)+" today"))
		}
		return append(out, "", theme.TextMuted().Render("enter opens your conversation"))
	}
	if r.turn.Ask != "" {
		head("ASKED TO")
	}
	ask := kit.WrapWords(r.turn.Ask, w)
	if len(ask) > 3 {
		ask = append(ask[:2:2], kit.ClipEllipsis(ask[2]+" …", w))
	}
	for _, l := range ask {
		out = append(out, theme.TextStyle().Render(l))
	}
	facts := kit.Count(r.turn.Steps, "tool call")
	if r.turn.Tokens > 0 {
		facts += fmt.Sprintf(" · %.1fk tokens", float64(r.turn.Tokens)/1000)
	}
	if r.turn.CostUSD > 0 {
		facts += " · " + usd(r.turn.CostUSD)
	}
	out = append(out, theme.TextMuted().Render(facts), "")
	head("TRAIL")
	if len(r.turn.Trail) == 0 {
		return append(out, theme.TextMuted().Render(crewDoing(r.turn)))
	}
	trail := r.turn.Trail
	if room := maxInt(h-len(out), 1); len(trail) > room {
		trail = trail[len(trail)-room:]
	}
	for i, s := range trail {
		st, dot := theme.TextMuted(), theme.TextMuted().Render(theme.GlyphBullet)
		if i == len(trail)-1 {
			st, dot = theme.TextStyle(), theme.InfoText().Render(theme.GlyphDot)
		}
		at := theme.TextMuted().Render(fmt.Sprintf("%5s", elapsed(s.At.Sub(r.turn.Since))))
		out = append(out, kit.ClipEllipsis(at+" "+dot+" "+st.Render(s.Text), w))
	}
	return out
}

// elapsed is a clock: 0:07, 12:31, 1:02:09.
func elapsed(d time.Duration) string {
	s := int(max(d, 0) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// usd is money at a glance: two decimals, or "<$0.01".
func usd(v float64) string {
	if v > 0 && v < 0.01 {
		return "<$0.01"
	}
	return fmt.Sprintf("$%.2f", v)
}
