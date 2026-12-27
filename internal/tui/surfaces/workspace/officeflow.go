package workspace

import (
	"slices"
	"strings"

	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/office"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// The workflow row (F-219): the way of the work from idea to done, with
// live counts, and the one step that waits for you.

// flowStep is the next step. do is nil when there is nothing to do.
type flowStep struct {
	label string
	stage int
	do    func()
}

// Stages of the row. The four in the middle are the board's lanes.
const (
	stageIdeas = iota
	stageBacklog
	stageActive
	stageReview
	stageDone
)

var flowStages = [...]string{"Ideas", "Backlog", "Active", "Review", "Done"}

const (
	flowNextKey  = "flow:next"
	flowStageKey = "flow:"
)

// flowNext picks the next step from what the stores say, most urgent
// first: a review, a card nobody has, a card nobody started, a new task.
// Agents that ask come before all of these (flowLine), on every frame.
func (m *Model) flowNext() flowStep {
	if m.taskStore == nil {
		return flowStep{}
	}
	if n := m.office.open; n > 0 {
		return flowStep{"Review " + kit.Count(n, "open change"), stageReview, func() { m.enter(office.SpotReview) }}
	}
	var checked, free, waiting *tasks.Task
	open := 0
	for _, tk := range m.taskStore.List() {
		switch {
		case tk.Status == tasks.Done:
			continue
		case tk.Status == tasks.InReview && checked == nil:
			checked = &tk
		case tk.Status == tasks.Backlog && tk.Assignee == "" && (free == nil || urgency(tk) > urgency(*free)):
			free = &tk
		case tk.Status == tasks.Backlog && tk.Assignee != "" && (waiting == nil || urgency(tk) > urgency(*waiting)):
			waiting = &tk
		}
		open++
	}
	switch {
	case checked != nil:
		return flowStep{"Check “" + checked.Title + "”", stageReview, func() { m.showCard(checked.Slug, false) }}
	case free != nil:
		return flowStep{"Give “" + free.Title + "” to someone", stageBacklog, func() { m.showCard(free.Slug, true) }}
	case waiting != nil:
		return flowStep{"Start “" + waiting.Title + "”", stageBacklog, func() { m.showCard(waiting.Slug, false) }}
	case open == 0:
		return flowStep{"Create a task", stageBacklog, func() { m.OpenNewTask() }}
	}
	return flowStep{}
}

func urgency(tk tasks.Task) int { return slices.Index(tasks.Priorities, tk.Priority) }

// showCard opens a card on the board, on the question who takes it when
// assign is set.
func (m *Model) showCard(slug string, assign bool) {
	tk, ok := m.taskByslug(slug)
	if !ok {
		m.inboxHint = "that card is gone"
		return
	}
	m.card, m.boardFilter = nil, ""
	m.selectSection(secBoard)
	m.followCardIntoLane(slug)
	if assign {
		m.openAssignPicker(tk)
		return
	}
	m.openCardPage(tk)
}

// flowNow is the step to show: somebody who asks, else what the stores say.
func (m *Model) flowNow() flowStep {
	rows, cur := m.officeRows()
	if cur >= 0 && rows[cur].ask != nil {
		return flowStep{"Answer " + m.agentName(rows[cur].agent), stageActive, nil}
	}
	for _, r := range rows {
		if r.ask != nil {
			return flowStep{"Answer " + m.agentName(r.agent), stageActive, func() { m.pickAgent(r.agent) }}
		}
	}
	return m.office.next
}

// flowLine draws the row. A stage and the next step are clickable.
func (m *Model) flowLine(w int) (string, []kit.ButtonSpan) {
	counts := [len(flowStages)]int{m.office.sessions, m.office.board[0], m.office.board[1], m.office.board[2], m.office.board[3]}
	if m.office.open > 0 { // the stage opens the Reviewer, so it counts what is there
		counts[stageReview] = m.office.open
	}
	next := m.flowNow()
	var b strings.Builder
	var spans []kit.ButtonSpan
	at := 0
	put := func(s, key string) {
		n := ansi.Width(s)
		if key != "" {
			spans = append(spans, kit.ButtonSpan{From: at, To: at + n, Key: key})
		}
		b.WriteString(s)
		at += n
	}
	for i, name := range flowStages {
		if i > 0 {
			put(theme.TextDim().Render(" → "), "")
		}
		s := theme.TextMuted().Render(name+" ") + theme.TextStyle().Bold(counts[i] > 0).Render(itoa(counts[i]))
		if next.label != "" && i == next.stage {
			s = theme.AccentText().Bold(true).Render(name + " " + itoa(counts[i]))
		}
		put(s, flowStageKey+itoa(i))
	}
	room := w - at - 3
	switch {
	case room < 16:
	case next.label == "":
		put(theme.TextDim().Render("   "+kit.ClipEllipsis("nothing waits for you", room)), "")
	case next.do == nil:
		put(theme.AccentText().Render("   "+kit.ClipEllipsis(next.label, room)), "")
	default:
		put("   ", "")
		put(theme.AccentText().Bold(true).Render("space ")+theme.TextStyle().Render(kit.ClipEllipsis(next.label, room-6)), flowNextKey)
	}
	return b.String(), spans
}

// flowKey runs a click on the row, or the space key; false when the key is
// not the row's.
func (m *Model) flowKey(key string) bool {
	if key == flowNextKey {
		if s := m.flowNow(); s.do != nil {
			s.do()
		}
		return true
	}
	stage, ok := strings.CutPrefix(key, flowStageKey)
	if !ok {
		return false
	}
	switch i := int(stage[0] - '0'); {
	case i == stageIdeas:
		m.enter(office.SpotMeeting)
	case i == stageReview && m.office.open > 0:
		m.enter(office.SpotReview)
	default:
		m.enter(office.SpotBoard)
		m.boardActive = i - stageBacklog
	}
	return true
}
