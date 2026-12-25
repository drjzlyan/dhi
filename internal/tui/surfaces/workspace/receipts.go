package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/fsx"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/theme"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// Finished work (F-194): the cards agents took a turn on, as receipts.

const receiptsShown = 8 // older finished cards live on the board

type outcome uint8

const (
	outcomeTurn    outcome = iota // the turn ended, the card is still open
	outcomeReview                 // waits for your review
	outcomeShipped                // done
	outcomeFailed                 // the last run failed
)

type receipt struct {
	task   tasks.Task
	last   tasks.Run
	what   outcome
	fresh  bool // finished since you last had CREW open
	cost   float64
	priced bool // every run reported a cost
}

// receipts folds cards into finished work, newest first. busy names the
// cards someone is on right now.
func receipts(ts []tasks.Task, busy map[string]bool, since time.Time) []receipt {
	var out []receipt
	for _, tk := range ts {
		if len(tk.Runs) == 0 || busy[tk.Slug] {
			continue
		}
		r := receipt{task: tk, priced: true}
		for _, run := range tk.Runs {
			if !run.Finished.Before(r.last.Finished) {
				r.last = run
			}
			r.cost += run.CostUSD
			r.priced = r.priced && run.HasCost
		}
		switch {
		case tk.Status == tasks.Done:
			r.what = outcomeShipped
		case r.last.Status != tasks.RunOK:
			r.what = outcomeFailed
		case tk.Status == tasks.InReview:
			r.what = outcomeReview
		}
		r.fresh = r.last.Finished.After(since)
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].last.Finished.After(out[j].last.Finished) })
	return out[:minInt(len(out), receiptsShown)]
}

func (r receipt) key() string { return "card:" + r.task.Slug }

// label is the outcome in words, with its glyph.
func (r receipt) label() (glyph, text string) {
	switch r.what {
	case outcomeReview:
		return theme.WarningText().Render(theme.GlyphDiamond), theme.WarningText().Render("ready to review")
	case outcomeShipped:
		return theme.SuccessText().Render(theme.GlyphCheck), theme.SuccessText().Render("shipped")
	case outcomeFailed:
		return theme.DangerText().Render(theme.GlyphCross), theme.DangerText().Render("failed")
	}
	return theme.InfoText().Render(theme.GlyphDot), theme.TextDim().Render("turn finished")
}

// finished is this workspace's finished work, given the crew rows; what
// ended after since is new.
func (m *Model) finished(rows []crewRow, since time.Time) []receipt {
	if m.taskStore == nil {
		return nil
	}
	busy := map[string]bool{}
	for _, r := range rows {
		if r.turn.ID != 0 {
			busy[r.turn.Task] = true
		}
	}
	if since.IsZero() {
		since = m.now() // the mark is not read yet: claim nothing
	}
	return receipts(m.taskStore.List(), busy, since)
}

// Fresh is the start page's line about results you have not seen: "" when
// there are none. Seen counts at once here; CREW keeps its marks until the
// next visit.
func (m *Model) Fresh() string {
	if m.ws == nil {
		return ""
	}
	n := map[outcome]int{}
	for _, r := range m.finished(m.crewRows(), m.live.seenTo) {
		if r.fresh {
			n[r.what]++
		}
	}
	var parts []string
	for _, p := range []struct {
		o    outcome
		text string
	}{{outcomeReview, "ready to review"}, {outcomeFailed, "failed"}, {outcomeShipped, "shipped"}, {outcomeTurn, "finished"}} {
		if n[p.o] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n[p.o], p.text))
		}
	}
	return strings.Join(parts, " · ")
}

// ---- the "seen" mark ----

type crewSeenMsg struct{ at time.Time }

type crewSeenFile struct {
	At time.Time `json:"at"`
}

func crewSeenPath(root string) string {
	return filepath.Join(root, workspace.DHIDir, "tmp", "crew-seen.json")
}

// readCrewSeen loads the mark; with none (a first launch), now becomes it.
func (m *Model) readCrewSeen() tea.Cmd {
	path, now := crewSeenPath(m.ws.Root), m.now()
	return func() tea.Msg {
		var f crewSeenFile
		if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &f) == nil && !f.At.IsZero() {
			return crewSeenMsg{at: f.At}
		}
		writeCrewSeen(path, now)
		return crewSeenMsg{at: now}
	}
}

func writeCrewSeen(path string, at time.Time) {
	b, _ := json.Marshal(crewSeenFile{At: at})
	if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
		_ = fsx.WriteAtomic(path, b, 0o644) // lost: results show as new once more
	}
}

// markCrewSeen records that the results on screen were seen. They keep
// their mark until CREW is opened again.
func (m *Model) markCrewSeen() tea.Cmd {
	if m.live.since.IsZero() || m.officeOn() { // the office only counts them
		return nil
	}
	newest := m.live.seenTo
	for _, r := range m.finished(m.crewRows(), m.live.since) {
		if r.last.Finished.After(newest) {
			newest = r.last.Finished
		}
	}
	if !newest.After(m.live.seenTo) {
		return nil
	}
	m.live.seenTo = newest
	path := crewSeenPath(m.ws.Root)
	return func() tea.Msg { writeCrewSeen(path, newest); return nil }
}

// ---- keys ----

func (m *Model) receiptKey(r *receipt, key string) bool {
	switch key {
	case "enter":
		if r.what == outcomeReview && m.openReview != nil {
			if id := m.reviewIDFor(r.task.Slug); id != "" && m.openReview(id) {
				return true
			}
		}
		m.openTrace(r.task, r.last.ID)
	case "r":
		m.openTrace(r.task, "")
	default:
		return false
	}
	return true
}

func (m *Model) receiptHints(r *receipt) []string {
	if r.what == outcomeReview && m.reviewIDFor(r.task.Slug) != "" {
		return []string{"enter review", "r trace"}
	}
	return []string{"enter trace"}
}

// ---- drawing ----

func (m *Model) receiptLine(r *receipt, w int, selected bool) string {
	mark, name := "  ", theme.TextDim()
	if r.fresh {
		name = theme.TextStyle()
	}
	if selected {
		mark, name = theme.TabActive().Render(theme.GlyphCursor)+" ", theme.TabActive()
	}
	glyph, what := r.label()
	slugW := clampInt(w/4, 12, 24)
	left := mark + glyph + " " + name.Render(padTo(kit.ClipEllipsis(r.task.Slug, slugW), slugW)) + " " + padToANSI(what, 16)
	at := timeAgo(r.last.Finished, m.now())
	right := theme.TextMuted().Render(fmt.Sprintf(" %4s", at))
	if r.fresh {
		right = theme.AccentText().Render(" new") + right
	}
	mid := maxInt(w-ansi.Width(left)-ansi.Width(right), 0)
	who := theme.TextMuted().Render(r.last.Agent)
	if r.priced && w >= 60 {
		who += theme.TextMuted().Render(" · " + usd(r.cost))
	}
	line := kit.ClipEllipsis(left+padToANSI(kit.ClipEllipsis(who, mid), mid)+right, w)
	if selected {
		return kit.PaintRow(line, w, theme.SelectionBg())
	}
	return line
}

// receiptDetail is the selected result in full.
func (m *Model) receiptDetail(r *receipt, w, h int) []string {
	glyph, what := r.label()
	out := []string{theme.AccentText().Render(r.task.Slug), glyph + " " + what, ""}
	for _, l := range kit.WrapWords(r.task.Title, w) {
		out = append(out, theme.TextStyle().Render(l))
	}
	fact := func(k, v string) {
		out = append(out, theme.TextMuted().Render(padTo(k, 7))+theme.TextDim().Render(kit.ClipEllipsis(v, maxInt(w-7, 4))))
	}
	out = append(out, "")
	fact("by", r.last.Agent+" · "+timeAgo(r.last.Finished, m.now())+agoSuffix(r.last.Finished, m.now()))
	work := kit.Count(len(r.task.Runs), "run") + " · last took " + elapsed(r.last.Finished.Sub(r.last.Started))
	if r.priced {
		work += " · " + usd(r.cost)
	}
	fact("work", work)
	if r.task.TestsPass {
		fact("tests", "passed")
	}
	if r.task.PRNumber > 0 {
		pr := fmt.Sprintf("#%d", r.task.PRNumber)
		if r.task.PRURL != "" {
			pr += " " + r.task.PRURL
		}
		fact("PR", pr)
	}
	said, head := r.last.Summary, "WHAT "+strings.ToUpper(r.last.Agent)+" SAID"
	if r.what == outcomeFailed && r.last.Error != "" {
		said, head = r.last.Error, "WHY IT FAILED"
	}
	if said = strings.Join(strings.Fields(said), " "); said == "" {
		return out
	}
	out = append(out, "", theme.SectionHeader().Render(head))
	lines := kit.WrapWords(said, w)
	if room := maxInt(h-len(out), 1); len(lines) > room {
		lines = append(lines[:room-1:room-1], kit.ClipEllipsis(lines[room-1]+" …", w))
	}
	for _, l := range lines {
		out = append(out, theme.TextStyle().Render(l))
	}
	return out
}

func agoSuffix(at, now time.Time) string {
	if timeAgo(at, now) == "now" {
		return ""
	}
	return " ago"
}
