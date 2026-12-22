package workspace

import (
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/crew"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

var noEngine = crew.Problem{Why: "no coding agent is chosen for atlas", Fix: "cli"}

// F-185: a channel nobody can answer in says why, wide and narrow.
func TestChannelNamesACrewThatCannotStart(t *testing.T) {
	for _, w := range []int{60, 130} {
		p, _, _, _ := newPaneFixture(t)
		p.rt, p.crew = nil, noEngine
		v := ansi.Strip(strings.Join(p.render(w, 20), "\n"))
		if !strings.Contains(v, "atlas") || !strings.Contains(v, "Coding agent") {
			t.Errorf("width %d hides the reason:\n%s", w, v)
		}
	}
}

func newBoard(t *testing.T) (*Model, *tasks.Store) {
	t.Helper()
	m, ws := newSurface(t)
	store, err := tasks.Open(ws)
	if err != nil {
		t.Fatal(err)
	}
	m.taskStore, m.sec = store, secBoard
	return m, store
}

// F-186: a title is enough; the id follows it until you edit it, and a
// taken id gets a number.
func TestNewTaskFromTitle(t *testing.T) {
	m, store := newBoard(t)
	for i, want := range []string{"fix-login-race", "fix-login-race-2"} {
		m.HandleKey("n")
		typeInto(t, m, ntTitle, "Fix login race!")
		m.HandleKey("enter")
		if tk, ok := store.Get(want); !ok || tk.Title != "Fix login race!" || tk.Assignee != "" || tk.Team != "" {
			t.Fatalf("card %d = %+v err=%q", i, tk, m.form.err)
		}
	}
	m.HandleKey("n")
	typeInto(t, m, ntTitle, "One")
	typeInto(t, m, ntID, "mine")
	typeInto(t, m, ntTitle, "Two")
	if got := m.form.values()[ntID]; got != "mine" {
		t.Fatalf("an edited id followed the title: %q", got)
	}
	m.HandleKey("tab") // to id
	for range "mine" {
		m.HandleKey("backspace")
	}
	m.HandleKey("shift+tab")
	m.HandleKey("x")
	if got := m.form.values()[ntID]; got != "twox" {
		t.Fatalf("an emptied id must follow again: %q", got)
	}
}

func TestNewTaskAssigneeIsAChoice(t *testing.T) {
	m, store := newBoard(t)
	m.HandleKey("n")
	typeInto(t, m, ntTitle, "Mine")
	m.HandleKey("tab")
	m.HandleKey("tab")
	m.HandleKey("right") // nobody → you
	m.HandleKey("enter")
	if tk, _ := store.Get("mine"); tk.Assignee != "you" {
		t.Fatalf("card = %+v err=%q", tk, m.form.err)
	}
}

// F-186: dialogs and the assignee picker own the keys.
func TestBoardDialogsWithholdHints(t *testing.T) {
	m, _ := newBoard(t)
	m.HandleKey("n")
	if _, h := m.Hints(); len(h) != 0 {
		t.Fatalf("hints under the form: %v", h)
	}
	typeInto(t, m, ntTitle, "One")
	m.HandleKey("enter")
	if _, h := m.Hints(); len(h) == 0 {
		t.Fatal("hints did not return")
	}
	m.HandleKey("a")
	if m.assign == nil {
		t.Fatal("no picker")
	}
	if _, h := m.Hints(); len(h) != 0 || !m.CapturesInput() {
		t.Fatalf("picker: hints %v captures %v", h, m.CapturesInput())
	}
}

// F-188: the composer is the last body row whatever the width, the
// number of messages or the height.
func TestComposerStaysOnTheLastRow(t *testing.T) {
	for _, w := range []int{60, 130} {
		for _, h := range []int{6, 12, 30} {
			for _, posts := range []int{0, 1, 40} {
				p, _, _, _ := newPaneFixture(t)
				for i := 0; i < posts; i++ {
					p.post("hello")
				}
				rows := p.render(w, h)
				if len(rows) != h || !strings.Contains(ansi.Strip(rows[len(rows)-1]), "press i to write") {
					t.Errorf("%dx%d with %d posts: %d rows, last %q", w, h, posts, len(rows), ansi.Strip(rows[len(rows)-1]))
				}
			}
		}
	}
}

// F-188: typing keeps the newest message in view; it used to jump to the
// oldest.
func TestTypingKeepsTheNewestMessageInView(t *testing.T) {
	p, _, _, _ := newPaneFixture(t)
	p.post("the very first")
	for i := 0; i < 40; i++ {
		p.post("filler")
	}
	p.post("the newest")
	p.focus = true
	v := ansi.Strip(strings.Join(p.render(130, 16), "\n"))
	if !strings.Contains(v, "the newest") || strings.Contains(v, "the very first") {
		t.Fatalf("typing scrolled away from the newest:\n%s", v)
	}
	if strings.Contains(v, theme.GlyphCursor+" you") {
		t.Fatal("a message is marked while typing")
	}
}

// F-188: a channel opens on its newest message and follows arrivals;
// scrolled back, it stays put.
func TestChannelFollowsTheNewestMessage(t *testing.T) {
	p, _, _, _ := newPaneFixture(t)
	say := func(s string) { _, _ = p.bus.Post(bus.Message{Channel: "#general", Author: "scout", Text: s}) }
	for i := 0; i < 40; i++ {
		say("filler")
	}
	for _, w := range []int{60, 130} {
		p.placed = false
		view := func() string { return ansi.Strip(strings.Join(p.render(w, 16), "\n")) }
		say("last one")
		if !strings.Contains(view(), "last one") {
			t.Fatalf("width %d opened away from the newest:\n%s", w, view())
		}
		say("arrived later")
		if !strings.Contains(view(), "arrived later") {
			t.Fatalf("width %d did not follow", w)
		}
		for i := 0; i < 20; i++ {
			p.handleKey("k")
		}
		view()
		say("while reading back")
		if strings.Contains(view(), "while reading back") {
			t.Fatalf("width %d: an arrival moved a reader who scrolled back", w)
		}
		p.post("my reply")
		if !strings.Contains(view(), "my reply") {
			t.Fatalf("width %d: your own message is out of view", w)
		}
	}
}

// F-188: a narrow channel shows the approval its keys answer.
func TestNarrowChannelShowsThePendingAsk(t *testing.T) {
	p, _, _, _ := newPaneFixture(t)
	p.approvals = tools.NewApprovals()
	p.buildChannels([]string{"anvil"}, nil)
	p.openNamed("dm:anvil")
	done := park(t, p.approvals, "anvil", "/data/out")
	rows := p.render(60, 14)
	v := ansi.Strip(strings.Join(rows, "\n"))
	if !strings.Contains(v, "anvil asks") || !strings.Contains(v, "y yes") ||
		len(rows) != 14 || !strings.Contains(ansi.Strip(rows[13]), "press i to write") {
		t.Fatalf("narrow ask (%d rows):\n%s", len(rows), v)
	}
	p.handleKey("y")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// F-188: every line of a reply taller than the pane can be reached.
func TestLongReplyScrolls(t *testing.T) {
	p, _, _, _ := newPaneFixture(t)
	p.post("before")
	var text []string
	for i := 0; i < 60; i++ {
		text = append(text, "line"+itoa(100+i))
	}
	_, _ = p.bus.Post(bus.Message{Channel: "#general", Author: "scout", Text: strings.Join(text, "\n\n")})
	seen := map[string]bool{}
	look := func() {
		v := ansi.Strip(strings.Join(p.render(130, 16), "\n"))
		for _, l := range text {
			seen[l] = seen[l] || strings.Contains(v, l)
		}
	}
	for look(); p.skip < p.over; look() {
		p.handleKey("j")
	}
	for _, l := range text {
		if !seen[l] {
			t.Fatalf("%s is never shown", l)
		}
	}
	for i := 0; i < 60; i++ {
		p.handleKey("k")
		p.render(130, 16)
	}
	if p.cursor != 0 {
		t.Fatalf("k did not leave the long reply: cursor %d skip %d", p.cursor, p.skip)
	}
}

// F-186: the filter, search and reaction bars name their own keys.
func TestTypingBarsWithholdHints(t *testing.T) {
	m, _ := newBoard(t)
	m.HandleKey("/")
	if _, h := m.Hints(); len(h) != 0 {
		t.Fatalf("hints while filtering the board: %v", h)
	}
	p, _, _, _ := newPaneFixture(t)
	p.searching = true
	if h := p.hints(); len(h) != 0 {
		t.Fatalf("hints while searching: %v", h)
	}
	p.searching, p.reactPick = false, true
	if h := p.hints(); len(h) != 0 || !strings.Contains(ansi.Strip(p.reactBar()), "esc") {
		t.Fatalf("hints while reacting: %v", h)
	}
}
