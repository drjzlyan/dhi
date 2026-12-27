package workspace

import (
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

func flowRow(t *testing.T, m *Model) (string, int) {
	t.Helper()
	m.office.at = m.office.at.AddDate(-1, 0, 0) // read the stores again
	for y, l := range strings.Split(ansi.Strip(m.View()), "\n") {
		if strings.Contains(l, "Ideas ") && strings.Contains(l, "→") {
			return l, y
		}
	}
	return "", -1
}

// flowSurface is the office over an empty board.
func flowSurface(t *testing.T) *Model {
	t.Helper()
	m, _, _ := officeSurface(t)
	st, err := tasks.Open(m.ws)
	if err != nil {
		t.Fatal(err)
	}
	m.taskStore = st
	return m
}

func TestFlowNamesTheNextStep(t *testing.T) {
	m := flowSurface(t)
	add := func(slug, who string, p tasks.Priority) {
		t.Helper()
		if err := m.taskStore.Create(slug, "Card "+slug, who, ""); err != nil {
			t.Fatal(err)
		}
		if err := m.taskStore.SetPriority(slug, p); err != nil {
			t.Fatal(err)
		}
	}
	want := func(s string) {
		t.Helper()
		m.sec = secCrew
		if got := m.flowNext().label; got != s {
			t.Errorf("next = %q, want %q", got, s)
		}
	}
	want("Create a task")
	add("started", "forge", tasks.PriorityLow)
	want("Start “Card started”")
	add("low", "", tasks.PriorityLow)
	add("high", "", tasks.PriorityHigh)
	want("Give “Card high” to someone")
	if err := m.taskStore.SetStatus("low", tasks.InReview); err != nil {
		t.Fatal(err)
	}
	want("Check “Card low”")
	for _, s := range []string{"low", "high", "started"} {
		if err := m.taskStore.SetStatus(s, tasks.Active); err != nil {
			t.Fatal(err)
		}
	}
	want("")
}

func TestFlowRowOpensWhatItNames(t *testing.T) {
	m := flowSurface(t)
	if err := m.taskStore.Create("urgent", "Card urgent", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.taskStore.SetPriority("urgent", tasks.PriorityUrgent); err != nil {
		t.Fatal(err)
	}
	l, y := flowRow(t, m)
	if y < 0 {
		t.Fatal("no workflow row")
	}
	x := strings.Index(l, "Done")
	if !m.Click(ansi.Width(l[:x]), y) || m.sec != secBoard || m.boardActive != 3 {
		t.Errorf("Done opens section %v, lane %d", m.sec, m.boardActive)
	}
	m.sec = secCrew
	m.office.next = flowStep{label: "x", do: func() { m.showCard("urgent", true) }}
	m.flowKey(flowNextKey)
	if m.sec != secBoard || m.assign == nil || m.assign.slug != "urgent" {
		t.Errorf("space did not ask who takes the card: section %v, picker %+v", m.sec, m.assign)
	}
}

func TestWalkingTicksFaster(t *testing.T) {
	m, _, _ := officeSurface(t)
	theme.MotionForTest(t, true)
	m.View()
	m.office.busy = false
	if m.officeTickCmd(); m.office.pace != officeCalm {
		t.Errorf("calm pace = %v", m.office.pace)
	}
	s := m.office.sim
	rows, cur := m.officeRows()
	sc := m.officeScene(rows, cur)
	sc.Lanes = map[string]int{"a": 0}
	s.Set(sc, 130, 32)
	sc.Lanes = map[string]int{"a": 1}
	s.Set(sc, 130, 32)
	if m.officeTickCmd(); m.office.pace != officeWalk {
		t.Errorf("pace while a card moves = %v", m.office.pace)
	}
}

// Somebody who waits for you comes before every card.
func TestFlowAnswersComeFirst(t *testing.T) {
	m, _, _ := officeSurface(t)
	ask(t, m, "sage", "/etc/hosts")
	m.pickAgent("forge")
	if l, _ := flowRow(t, m); !strings.Contains(l, "space Answer ") {
		t.Fatalf("sage asks, the row says %q", l)
	}
	m.HandleKey("space")
	if m.live.sel != "sage" || m.sec != secCrew {
		t.Fatalf("space leads to %q, want sage", m.live.sel)
	}
	if l, _ := flowRow(t, m); strings.Contains(l, "space ") {
		t.Errorf("sage is on screen, space has nothing left to do: %q", l)
	}
}

// The review stage counts what its click opens.
func TestFlowReviewCountsWhatItOpens(t *testing.T) {
	m := flowSurface(t)
	m.View()
	m.office.open, m.office.at = 2, m.now()
	m.office.next = m.flowNext()
	if l, _ := m.flowLine(120); !strings.Contains(ansi.Strip(l), "Review 2 → Done 0   space Review 2 open changes") {
		t.Errorf("row: %q", ansi.Strip(l))
	}
}

// Leaving the board on its number must not leave the office deaf.
func TestHomeLeavesNothingThatTakesTheKeys(t *testing.T) {
	for name, open := range map[string]func(m *Model){
		"who takes it": func(m *Model) { m.showCard("a", true) },
		"board filter": func(m *Model) { m.sec = secBoard; m.HandleKey("/") },
		"composer":     func(m *Model) { m.sec = secChannels; m.HandleKey("i") },
	} {
		m := flowSurface(t)
		if err := m.taskStore.Create("a", "Card a", "", ""); err != nil {
			t.Fatal(err)
		}
		if open(m); !m.CapturesInput() {
			t.Fatalf("%s takes no text", name)
		}
		m.Home()
		m.View()
		was := m.live.drawn
		if m.HandleKey("right"); m.CapturesInput() || m.live.sel == "" || m.live.sel == was {
			t.Errorf("%s: the office does not hear the keys (%q → %q)", name, was, m.live.sel)
		}
	}
}
