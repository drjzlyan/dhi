package settings

import (
	"context"
	"fmt"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/autopilot"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// ---- AUTOPILOTS section (F-023): CRUD + run-now ----
//
// Execution stays wired to the workspace surface (ADR-0014 §5): launch
// catch-up and the tick chain live there. This section edits cards and
// triggers explicit runs through the same seam.

func (m *Model) autoRows() []autopilot.Card {
	if m.d.Autopilots == nil {
		return nil
	}
	return m.d.Autopilots.List()
}

func (m *Model) autopilotsKey(key string) bool {
	rows := m.autoRows()
	switch key {
	case "j", "down":
		if m.autoCur < len(rows)-1 {
			m.autoCur++
			m.flash = ""
		}
		return true
	case "k", "up":
		if m.autoCur > 0 {
			m.autoCur--
			m.flash = ""
		}
		return true
	case "t":
		m.addRituals()
		return true
	case "i":
		m.toggleInitiative()
		return true
	case "n":
		if m.d.Autopilots == nil {
			return false
		}
		m.openFormDialog("new autopilot", dlgAutoNew, "",
			kit.NewTextField("slug", ""),
			kit.NewTextField("name", ""),
			kit.NewTextField("agent", ""),
			kit.NewTextField("prompt", ""),
			kit.NewTextField("schedule", "daily 09:00"))
		return true
	case "e":
		if m.d.Autopilots == nil || m.autoCur >= len(rows) {
			return false
		}
		card := rows[m.autoCur]
		if err := m.d.Autopilots.SetEnabled(card.Slug, !card.Enabled); err != nil {
			m.flash = "failed: " + err.Error()
			return true
		}
		if card.Enabled {
			m.flash = card.Slug + " paused"
		} else {
			m.flash = card.Slug + " armed"
		}
		return true
	case "r":
		if m.autoCur < len(rows) {
			if err := m.runAutopilotNow(rows[m.autoCur].Slug); err != nil {
				m.flash = "failed: " + err.Error()
				return true
			}
			m.flash = rows[m.autoCur].Slug + " dispatched"
			return true
		}
	case "x", "d":
		if m.autoCur < len(rows) {
			m.openConfirmDialog("remove autopilot",
				"remove autopilot "+rows[m.autoCur].Slug+"?",
				rows[m.autoCur].Slug, dlgAutoDelete)
			return true
		}
	case "o":
		if m.autoCur < len(rows) {
			m.showLastRun(rows[m.autoCur])
			return true
		}
	case "c":
		if m.d.Autopilots == nil || m.autoCur >= len(rows) {
			return false
		}
		card := rows[m.autoCur]
		if err := m.d.Autopilots.SetCreateTask(card.Slug, !card.CreateTask); err != nil {
			m.flash = "failed: " + err.Error()
			return true
		}
		if card.CreateTask {
			m.flash = card.Slug + " task cards off"
		} else {
			m.flash = card.Slug + " task cards on"
		}
		return true
	}
	return false
}

func (m *Model) submitAutoNew() {
	if m.d.Autopilots == nil {
		m.dform.SetError("autopilot store unavailable")
		return
	}
	vals := m.dform.Values()
	slug := vals[0]
	sch, err := autopilot.ParseSchedule(vals[4])
	if err != nil {
		m.dform.SetError(err.Error())
		return
	}
	if _, err := m.d.Autopilots.Create(slug, vals[1], vals[2], vals[3], sch); err != nil {
		m.dform.SetError(err.Error())
		return
	}
	m.closeDialog()
	m.flash = "autopilot " + slug + " created"
}

// runAutopilotNow executes one card immediately through the same seam
// as the workspace (post to the DM, dispatch, success-only MarkRan).
func (m *Model) runAutopilotNow(slug string) error {
	if m.d.Autopilots == nil {
		return fmt.Errorf("autopilot store unavailable")
	}
	c, ok := m.d.Autopilots.Get(slug)
	if !ok {
		return fmt.Errorf("autopilot %q not found", slug)
	}
	if m.d.Runtime == nil {
		return fmt.Errorf("autopilot %q: no agent runtime installed", slug)
	}
	ok, err := m.agentOnRoster(c.Agent)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("autopilot %q: agent %q not on roster (recheck autopilot card or roster)",
			c.Slug, c.Agent)
	}
	if err := c.CanStart(m.d.Runtime); err != nil {
		return err
	}
	msg := bus.Message{
		Channel: "dm:" + c.Agent,
		Author:  bus.Human,
		Kind:    bus.KindAuto,
		Text:    "[autopilot " + c.Slug + "] " + c.Prompt,
		At:      m.now(),
	}
	posted := msg
	if m.d.Bus != nil {
		p, err := m.d.Bus.Post(msg)
		if err != nil {
			return fmt.Errorf("autopilot %q: %w", c.Slug, err)
		}
		posted = p
	}
	if c.CreateTask && m.d.Bus != nil && m.d.Tasks != nil {
		tslug := "auto-" + c.Slug + "-" + fmt.Sprintf("%d", posted.ID)
		if len(tslug) > 48 {
			tslug = tslug[:48]
		}
		if err := m.d.Tasks.Create(tslug, c.Name+" run", c.Agent, ""); err == nil {
			_ = m.d.Tasks.BindThread(tslug, "dm:"+c.Agent, posted.ID)
		}
	}
	go c.Start(context.Background(), m.d.Runtime, posted)
	return m.d.Autopilots.MarkRan(c.Slug, m.now())
}

// showLastRun renders the newest recorded run for the card's agent in
// a read-only modal (the full replay pane stays on the board, F-021).
func (m *Model) showLastRun(card autopilot.Card) {
	if m.d.Tasks == nil {
		m.flash = "task store unavailable — no run history"
		return
	}
	run, ok := newestAgentRun(m.d.Tasks, card.Agent)
	if !ok {
		m.flash = "no run records for " + card.Agent
		return
	}
	lines := []string{
		"status  " + string(run.Status),
		"runtime " + run.Runtime,
		"finished " + run.Finished.Format("15:04"),
	}
	if run.Error != "" {
		lines = append(lines, theme.DangerText().Render("error   "+run.Error))
	}
	if run.Summary != "" {
		s := run.Summary
		if len(s) > 200 {
			s = s[:197] + "…"
		}
		lines = append(lines, "", s)
	}
	lines = append(lines, "", theme.TextMuted().Render(run.Transcript))
	m.openDisplayDialog("last run — "+card.Slug, lines)
}

// newestAgentRun mirrors the workspace's routing helper: the most
// recently finished run recorded by id across all cards.
func newestAgentRun(store *tasks.Store, id string) (tasks.Run, bool) {
	var best tasks.Run
	ok := false
	for _, tk := range store.List() {
		for _, r := range tk.Runs {
			if r.Agent != id {
				continue
			}
			if !ok || r.Finished.After(best.Finished) {
				best, ok = r, true
			}
		}
	}
	return best, ok
}

func (m *Model) autopilotsView() []string {
	if m.d.Autopilots == nil {
		return []string{theme.TextDim().Render(
			"(autopilot store unavailable — not inside a workspace)")}
	}
	rows := m.autoRows()
	out := []string{}
	if w := m.d.Autopilots.Warnings(); len(w) > 0 {
		out = append(out, theme.DangerText().Render(
			kit.Count(len(w), "malformed card")+" skipped"))
	}
	if len(rows) == 0 {
		out = append(out, theme.TextDim().Render(
			"(no autopilots — \"n\" to schedule one, \"i\" to let the team look, test and plan on its own)"))
		return out
	}
	out = append(out, theme.TextMuted().Render(
		"  "+padTo("name", 20)+padTo("agent", 12)+padTo("schedule", 28)+
			padTo("next-due", 16)+"last-result"))
	for i, card := range rows {
		style := theme.TextDim()
		if i == m.autoCur {
			style = theme.TabActive()
		}
		sched := card.Schedule.String()
		if !card.Enabled {
			sched = "paused " + sched
		}
		line := cursorGlyph(i == m.autoCur) +
			style.Render(padTo(card.Name, 20)) +
			theme.Hint().Render(padTo(card.Agent, 12)) +
			style.Render(padTo(sched, 28)) +
			theme.Hint().Render(padTo(m.autoNext(card), 16)) +
			theme.TextDim().Render(m.autoResult(card))
		if card.Mode != "" {
			line += theme.Hint().Render("  read-only")
		}
		if card.CreateTask {
			line += theme.WarningText().Render("  task")
		}
		out = append(out, line)
	}
	return out
}

func (m *Model) autoNext(c autopilot.Card) string {
	now := m.now()
	if c.Enabled && c.Due(now) {
		return "due"
	}
	t, ok := c.Next(now)
	if !ok {
		return "-"
	}
	switch c.Schedule.Kind {
	case autopilot.KindInterval:
		return "soon"
	default:
		y, mo, d := now.Date()
		ty, tmo, td := t.Date()
		if y == ty && mo == tmo && d == td {
			return t.Format("15:04")
		}
		return t.Format("Mon 15:04")
	}
}

func (m *Model) autoResult(c autopilot.Card) string {
	if c.LastRun.IsZero() {
		return "-"
	}
	if m.d.Tasks != nil {
		if r, ok := newestAgentRun(m.d.Tasks, c.Agent); ok {
			return string(r.Status)
		}
	}
	return "ran " + c.LastRun.Format("15:04")
}

func cursorGlyph(on bool) string {
	if on {
		return theme.GlyphCursor + " "
	}
	return "  "
}

// toggleInitiative turns the team's own read-only chores on or off (F-210).
func (m *Model) toggleInitiative() {
	if m.d.Autopilots == nil {
		m.flash = "initiative unavailable (not inside a workspace)"
		return
	}
	on := !m.d.Autopilots.Initiative()
	var team []autopilot.Member
	rows, _ := m.agentRows()
	for _, r := range rows {
		if !r.archived {
			team = append(team, autopilot.Member{ID: r.id, Role: r.role})
		}
	}
	if err := m.d.Autopilots.SetInitiative(on, team); err != nil {
		m.flash = "failed: " + err.Error()
		return
	}
	if on {
		m.flash = "your team now looks, tests and plans on its own; it changes nothing without your yes"
	} else {
		m.flash = "your team waits for you"
	}
}

// addRituals adds the team rituals (F-071): a daily standup per team led
// by an agent, a weekly self-review per agent — paused, so the human arms
// the ones they want with e.
func (m *Model) addRituals() {
	if m.d.Autopilots == nil || m.d.Org == nil {
		m.flash = "rituals unavailable (not inside a workspace)"
		return
	}
	leads := map[string]string{}
	var teams []string
	rows, _ := m.agentRows()
	rostered := map[string]bool{}
	var agents []string
	for _, r := range rows {
		if !r.archived {
			rostered[r.id] = true
			agents = append(agents, r.id)
		}
	}
	for _, t := range m.d.Org.Teams() {
		teams = append(teams, t.Name)
		if rostered[t.Lead] {
			leads[t.Name] = t.Lead
		}
	}
	n, err := m.d.Autopilots.AddRituals(autopilot.Rituals(leads, teams, agents))
	switch {
	case err != nil:
		m.flash = "failed: " + err.Error()
	case n == 0:
		m.flash = "every ritual is already here"
	default:
		m.flash = "added " + kit.Count(n, "ritual") + ", paused — e arms the ones you want"
	}
}
